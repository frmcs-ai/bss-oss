package south

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

func testProfile() mapping.SubscriberProfile {
	return mapping.SubscriberProfile{
		Supi:          "imsi-001010000000001",
		ServingPlmn:   "00101",
		DefaultSlices: []mapping.Slice{{Sst: 1, Sd: "010203"}},
		UeAmbrUp:      "1 Gbps",
		UeAmbrDown:    "2 Gbps",
		ChargingChars: "0400",
		Sessions: []mapping.Session{
			{Slice: mapping.Slice{Sst: 1, Sd: "010203"}, Dnn: "internet", FiveQi: 9, ArpPriority: 8},
		},
	}
}

type recorded struct {
	method, path, provRef string
	body                  []byte
}

// fakeUDR records every write and answers like the Phase-1 UDR.
func fakeUDR(t *testing.T, status int) (*httptest.Server, *[]recorded) {
	t.Helper()
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, recorded{
			method:  r.Method,
			path:    r.URL.Path,
			provRef: r.Header.Get("X-Provenance-Ref"),
			body:    body,
		})
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func startedClient(t *testing.T, endpoint string) *Nudr {
	t.Helper()
	c, err := New(Config{
		Endpoint:       endpoint,
		RequestTimeout: 2 * time.Second,
		DialTimeout:    time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Stop(context.Background()) })
	return c
}

func TestProvisionWritesAllDatasetsInOrder(t *testing.T) {
	srv, calls := fakeUDR(t, http.StatusCreated)
	c := startedClient(t, srv.URL)

	if err := c.Provision(context.Background(), testProfile(), "SO-42"); err != nil {
		t.Fatal(err)
	}

	var puts []recorded
	for _, r := range *calls {
		if r.method == http.MethodPut {
			puts = append(puts, r)
		}
	}
	wantPaths := []string{
		"/subscription-data/imsi-001010000000001/00101/provisioned-data/am-data",
		"/subscription-data/imsi-001010000000001/00101/provisioned-data/sm-data",
		"/subscription-data/imsi-001010000000001/00101/provisioned-data/smf-selection-subscription-data",
	}
	if len(puts) != len(wantPaths) {
		t.Fatalf("expected %d PUTs, got %d: %+v", len(wantPaths), len(puts), puts)
	}
	for i, want := range wantPaths {
		if puts[i].path != want {
			t.Errorf("PUT %d: path %q, want %q", i, puts[i].path, want)
		}
		if puts[i].provRef != "SO-42" {
			t.Errorf("PUT %d: provenance %q, want SO-42", i, puts[i].provRef)
		}
	}

	// sm-data body carries the field-map wire names.
	var smBody []map[string]interface{}
	if err := json.Unmarshal(puts[1].body, &smBody); err != nil {
		t.Fatalf("sm-data body: %v", err)
	}
	dnns := smBody[0]["dnnConfigurations"].(map[string]interface{})
	internet := dnns["internet"].(map[string]interface{})
	if _, ok := internet["5gQosProfile"]; !ok {
		t.Fatal("sm-data missing 5gQosProfile")
	}
	if internet["3gppChargingCharacteristics"] != "0400" {
		t.Fatal("sm-data missing charging characteristics fallback")
	}
}

// Replayed activates must converge: same profile → byte-identical writes.
func TestProvisionIdempotent(t *testing.T) {
	srv, calls := fakeUDR(t, http.StatusNoContent)
	c := startedClient(t, srv.URL)

	ctx := context.Background()
	if err := c.Provision(ctx, testProfile(), "SO-42"); err != nil {
		t.Fatal(err)
	}
	if err := c.Provision(ctx, testProfile(), "SO-42"); err != nil {
		t.Fatal(err)
	}

	var a, b []recorded
	for _, r := range *calls {
		if r.method != http.MethodPut {
			continue
		}
		if len(a) < 3 {
			a = append(a, r)
		} else {
			b = append(b, r)
		}
	}
	if len(a) != 3 || len(b) != 3 {
		t.Fatalf("expected 3+3 PUTs, got %d+%d", len(a), len(b))
	}
	for i := range a {
		if a[i].path != b[i].path || string(a[i].body) != string(b[i].body) {
			t.Errorf("replay diverged at PUT %d", i)
		}
	}
}

func TestProvisionRejectsInvalidProfile(t *testing.T) {
	srv, calls := fakeUDR(t, http.StatusCreated)
	c := startedClient(t, srv.URL)

	p := testProfile()
	p.Supi = "not-a-supi"
	if err := c.Provision(context.Background(), p, ""); err == nil {
		t.Fatal("expected validation error")
	}
	for _, r := range *calls {
		if r.method == http.MethodPut {
			t.Fatal("invalid profile must not reach the UDR")
		}
	}
}

func TestProvisionSurfacesServerError(t *testing.T) {
	srv, _ := fakeUDR(t, http.StatusInternalServerError)
	c := startedClient(t, srv.URL)

	err := c.Provision(context.Background(), testProfile(), "")
	if err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestGetAmDataNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	c := startedClient(t, srv.URL)

	_, err := c.GetAmData(context.Background(), "imsi-001010000000001", "00101")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestMethodsBeforeStart(t *testing.T) {
	c, err := New(Config{Endpoint: "http://udr.invalid", RequestTimeout: time.Second, DialTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.PutAmData(context.Background(), testProfile(), ""); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("want ErrNotStarted, got %v", err)
	}
}
