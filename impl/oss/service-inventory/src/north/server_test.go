package north

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

const base = "/tmf-api/serviceInventoryManagement/v4"

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, events.New("", "service-inventory", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func write(t *testing.T, ts *httptest.Server, method, path, writer string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, ts.URL+base+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if writer != "" {
		req.Header.Set("X-Writer-Id", writer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func record() map[string]interface{} {
	return map[string]interface{}{
		"state":                "active",
		"serviceSpecification": map[string]string{"id": "cfs-broadband"},
		"relatedEntity": []map[string]string{
			{"role": "serviceOrder", "id": "so-1"},
			{"role": "resourceFunction", "id": "rf-1"},
		},
	}
}

func TestSingleWriterEnforced(t *testing.T) {
	ts := newTest(t)
	if c, _ := write(t, ts, http.MethodPost, "/service", "", record()); c != http.StatusForbidden {
		t.Fatalf("no writer header: %d, want 403", c)
	}
	if c, _ := write(t, ts, http.MethodPost, "/service", "portal", record()); c != http.StatusForbidden {
		t.Fatalf("wrong writer: %d, want 403", c)
	}
	if c, _ := write(t, ts, http.MethodPost, "/service", "service-ordering", record()); c != http.StatusCreated {
		t.Fatalf("writer: %d, want 201", c)
	}
}

func TestProvenanceFilteredReads(t *testing.T) {
	ts := newTest(t)
	write(t, ts, http.MethodPost, "/service", "service-ordering", record())
	other := record()
	other["relatedEntity"] = []map[string]string{{"role": "serviceOrder", "id": "so-2"}}
	write(t, ts, http.MethodPost, "/service", "service-ordering", other)

	resp, _ := http.Get(ts.URL + base + "/service?relatedEntity.id=so-1")
	var out []map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out) != 1 {
		t.Fatalf("filtered read: %d records, want 1", len(out))
	}
}

func TestStateLifecycleAndTerminatedStaysQueryable(t *testing.T) {
	ts := newTest(t)
	_, created := write(t, ts, http.MethodPost, "/service", "service-ordering", record())
	id := created["id"].(string)

	if c, _ := write(t, ts, http.MethodPatch, "/service/"+id, "service-ordering", map[string]string{"state": "terminated"}); c != http.StatusOK {
		t.Fatalf("terminate: %d", c)
	}
	// Reader still sees it.
	resp, _ := http.Get(ts.URL + base + "/service/" + id)
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out["state"] != "terminated" {
		t.Fatalf("terminated record vanished: %v", out)
	}
	// Bad state rejected.
	if c, _ := write(t, ts, http.MethodPatch, "/service/"+id, "service-ordering", map[string]string{"state": "deleted"}); c != http.StatusBadRequest {
		t.Fatalf("bad state: %d", c)
	}
}
