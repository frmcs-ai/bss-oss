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

const base = "/tmf-api/incidentManagement/v4"

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, events.New("", "incident-management", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func call(t *testing.T, ts *httptest.Server, method, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, ts.URL+base+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func TestSourceRefDedupAndReleaseOnClose(t *testing.T) {
	ts := newTest(t)
	raise := map[string]interface{}{"severity": "major", "name": "linkDown", "sourceRef": "alarm-1", "category": "alarm"}

	c1, inc1 := call(t, ts, http.MethodPost, "/incident", raise)
	c2, inc2 := call(t, ts, http.MethodPost, "/incident", raise)
	if c1 != 201 || c2 != 200 || inc1["id"] != inc2["id"] {
		t.Fatalf("dedup failed: %d/%d %v/%v", c1, c2, inc1["id"], inc2["id"])
	}
	id := inc1["id"].(string)

	// Work it through the TMF724 workflow.
	for _, step := range []map[string]string{
		{"state": "acknowledged"},
		{"state": "inProgress"},
		{"state": "resolved", "resolution": "cell restarted by field ops"},
		{"state": "closed"},
	} {
		if c, out := call(t, ts, http.MethodPatch, "/incident/"+id, step); c != 200 {
			t.Fatalf("transition %v: %d %v", step, c, out)
		}
	}
	// Closing released the dedup slot — recurrence gets a fresh ticket.
	c3, inc3 := call(t, ts, http.MethodPost, "/incident", raise)
	if c3 != 201 || inc3["id"] == id {
		t.Fatalf("recurrence after close: %d %v", c3, inc3["id"])
	}
}

func TestWorkflowGuards(t *testing.T) {
	ts := newTest(t)
	_, inc := call(t, ts, http.MethodPost, "/incident", map[string]interface{}{"severity": "critical", "name": "x"})
	id := inc["id"].(string)

	if c, _ := call(t, ts, http.MethodPatch, "/incident/"+id, map[string]string{"state": "closed"}); c != http.StatusConflict {
		t.Fatalf("raised→closed must be illegal: %d", c)
	}
	if c, _ := call(t, ts, http.MethodPatch, "/incident/"+id, map[string]string{"state": "resolved"}); c != http.StatusBadRequest {
		t.Fatalf("resolve without resolution: %d, want 400", c)
	}
	if c, _ := call(t, ts, http.MethodPost, "/incident", map[string]interface{}{"severity": "catastrophic", "name": "y"}); c != http.StatusBadRequest {
		t.Fatalf("bad severity: %d", c)
	}
}

func TestFilteredList(t *testing.T) {
	ts := newTest(t)
	call(t, ts, http.MethodPost, "/incident", map[string]interface{}{"severity": "critical", "name": "a"})
	call(t, ts, http.MethodPost, "/incident", map[string]interface{}{"severity": "minor", "name": "b"})
	resp, _ := http.Get(ts.URL + base + "/incident?severity=critical")
	var out []map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out) != 1 {
		t.Fatalf("filter: %d, want 1", len(out))
	}
}
