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

const base = "/tmf-api/serviceCatalogManagement/v4"

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, events.New("", "service-catalog", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+base+"/serviceSpecification", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func TestSpecTreeAndOrderability(t *testing.T) {
	ts := newTest(t)
	// RFS leaves first, then the CFS composed of them.
	if c, _ := post(t, ts, map[string]interface{}{"id": "rfs-access", "name": "access"}); c != 201 {
		t.Fatalf("rfs create: %d", c)
	}
	post(t, ts, map[string]interface{}{"id": "rfs-core", "name": "core"})
	c, out := post(t, ts, map[string]interface{}{
		"id": "cfs-broadband", "name": "broadband",
		"serviceSpecRelationship": []map[string]string{
			{"relationshipType": "composedOf", "id": "rfs-access"},
			{"relationshipType": "composedOf", "id": "rfs-core"},
		}})
	if c != 201 || out["orderable"] == true {
		t.Fatalf("cfs create: %d orderable=%v (inDesign must not be orderable)", c, out["orderable"])
	}
	// Walk to active → orderable.
	for _, st := range []string{"inTest", "active"} {
		raw, _ := json.Marshal(map[string]string{"lifecycleStatus": st})
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+base+"/serviceSpecification/cfs-broadband", bytes.NewReader(raw))
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()
	}
	gr, _ := http.Get(ts.URL + base + "/serviceSpecification/cfs-broadband")
	var spec map[string]interface{}
	_ = json.NewDecoder(gr.Body).Decode(&spec)
	gr.Body.Close()
	if spec["orderable"] != true || len(spec["serviceSpecRelationship"].([]interface{})) != 2 {
		t.Fatalf("spec view wrong: %v", spec)
	}
}

func TestDanglingRelationshipRejected(t *testing.T) {
	ts := newTest(t)
	c, _ := post(t, ts, map[string]interface{}{
		"id": "cfs-bad", "name": "bad",
		"serviceSpecRelationship": []map[string]string{{"relationshipType": "composedOf", "id": "rfs-missing"}}})
	if c != http.StatusBadRequest {
		t.Fatalf("dangling rel: %d, want 400", c)
	}
}

func TestDuplicateIDRejected(t *testing.T) {
	ts := newTest(t)
	post(t, ts, map[string]interface{}{"id": "cfs-x", "name": "x"})
	if c, _ := post(t, ts, map[string]interface{}{"id": "cfs-x", "name": "x2"}); c != http.StatusConflict {
		t.Fatalf("duplicate id: %d, want 409 (immutability)", c)
	}
}
