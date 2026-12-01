package north

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

type fakeSouth struct {
	calls []mapping.SubscriberProfile
	refs  []string
	fail  error
}

func (f *fakeSouth) Provision(_ context.Context, p mapping.SubscriberProfile, ref string) error {
	if f.fail != nil {
		return f.fail
	}
	f.calls = append(f.calls, p)
	f.refs = append(f.refs, ref)
	return nil
}

func newTestServer(t *testing.T, south *fakeSouth) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{IdempotencyKey: "Idempotency-Key"}, NewStore(), south,
		events.New("", "provisioning-gateway", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func rfBody() []byte {
	return []byte(`{
	  "name": "sub-001",
	  "resourceCharacteristic": [
	    {"name": "supi", "value": "imsi-001010000000001"},
	    {"name": "plmn", "value": "00101"},
	    {"name": "allowedNssai", "value": [{"sst": 1, "sd": "010203", "default": true}]},
	    {"name": "ueAmbrUplink", "value": "1 Gbps"},
	    {"name": "ueAmbrDownlink", "value": "2 Gbps"},
	    {"name": "sessions", "value": [
	      {"sst": 1, "sd": "010203", "dnn": "internet", "fiveQi": 9, "arpPriority": 8}
	    ]}
	  ]
	}`)
}

const rfPath = "/tmf-api/resourceFunctionActivation/v4/resourceFunction"

func TestActivateHappyPath(t *testing.T) {
	south := &fakeSouth{}
	ts := newTestServer(t, south)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+rfPath, bytes.NewReader(rfBody()))
	req.Header.Set("X-Provenance-Ref", "SO-7")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, want 201", resp.StatusCode)
	}
	var out struct {
		ID               string `json:"id"`
		Href             string `json:"href"`
		OperationalState string `json:"operationalState"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.ID == "" || out.OperationalState != "enable" {
		t.Fatalf("bad body: %+v", out)
	}
	if len(south.calls) != 1 || south.calls[0].Supi != "imsi-001010000000001" {
		t.Fatalf("south not called correctly: %+v", south.calls)
	}
	if south.refs[0] != "SO-7" {
		t.Fatalf("provenance not forwarded: %q", south.refs[0])
	}

	// GET round-trips.
	get, _ := http.Get(ts.URL + rfPath + "/" + out.ID)
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get status %d", get.StatusCode)
	}
	get.Body.Close()
}

func TestIdempotentReplay(t *testing.T) {
	south := &fakeSouth{}
	ts := newTestServer(t, south)

	post := func() (int, string) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+rfPath, bytes.NewReader(rfBody()))
		req.Header.Set("Idempotency-Key", "key-1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out.ID
	}
	s1, id1 := post()
	s2, id2 := post()
	if s1 != http.StatusCreated || s2 != http.StatusOK {
		t.Fatalf("statuses %d/%d, want 201/200", s1, s2)
	}
	if id1 != id2 {
		t.Fatalf("replay produced a second resource: %s vs %s", id1, id2)
	}
	if len(south.calls) != 1 {
		t.Fatalf("south called %d times on replay, want 1", len(south.calls))
	}
}

func TestUnknownCharacteristicRejected(t *testing.T) {
	south := &fakeSouth{}
	ts := newTestServer(t, south)

	body := []byte(`{"resourceCharacteristic": [{"name": "supi", "value": "imsi-001010000000001"},
	  {"name": "plmn", "value": "00101"},
	  {"name": "allowedNssai", "value": [{"sst":1,"default":true}]},
	  {"name": "typo-characteristic", "value": "x"}]}`)
	resp, err := http.Post(ts.URL+rfPath, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", resp.StatusCode)
	}
	if len(south.calls) != 0 {
		t.Fatal("invalid request must not reach south")
	}
}

func TestSouthFailureRollsBackRecord(t *testing.T) {
	south := &fakeSouth{fail: errors.New("udr down")}
	ts := newTestServer(t, south)

	resp, err := http.Post(ts.URL+rfPath, "application/json", bytes.NewReader(rfBody()))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", resp.StatusCode)
	}
	list, _ := http.Get(ts.URL + rfPath)
	var out []interface{}
	_ = json.NewDecoder(list.Body).Decode(&out)
	list.Body.Close()
	if len(out) != 0 {
		t.Fatalf("failed activation left a record: %v", out)
	}
}

func TestPatchReprovisions(t *testing.T) {
	south := &fakeSouth{}
	ts := newTestServer(t, south)

	resp, _ := http.Post(ts.URL+rfPath, "application/json", bytes.NewReader(rfBody()))
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()

	patch := bytes.Replace(rfBody(), []byte(`"fiveQi": 9`), []byte(`"fiveQi": 7`), 1)
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+rfPath+"/"+created.ID, bytes.NewReader(patch))
	pr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	pr.Body.Close()
	if pr.StatusCode != http.StatusOK {
		t.Fatalf("patch status %d", pr.StatusCode)
	}
	if len(south.calls) != 2 || south.calls[1].Sessions[0].FiveQi != 7 {
		t.Fatalf("patch did not re-provision: %+v", south.calls)
	}
}

func TestDeleteRemovesRecord(t *testing.T) {
	south := &fakeSouth{}
	ts := newTestServer(t, south)

	resp, _ := http.Post(ts.URL+rfPath, "application/json", bytes.NewReader(rfBody()))
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+rfPath+"/"+created.ID, nil)
	dr, _ := http.DefaultClient.Do(req)
	dr.Body.Close()
	if dr.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", dr.StatusCode)
	}
	gr, _ := http.Get(ts.URL + rfPath + "/" + created.ID)
	gr.Body.Close()
	if gr.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: %d, want 404", gr.StatusCode)
	}
}

func TestUnimplementedTaskResources(t *testing.T) {
	ts := newTestServer(t, &fakeSouth{})
	for _, p := range []string{"/monitor", "/heal", "/scale", "/migrate", "/hub"} {
		resp, err := http.Get(ts.URL + "/tmf-api/resourceFunctionActivation/v4" + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotImplemented {
			t.Errorf("%s: status %d, want 501", p, resp.StatusCode)
		}
	}
}
