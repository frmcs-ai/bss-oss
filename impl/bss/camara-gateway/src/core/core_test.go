package core

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeIntentOss(t *testing.T, state string) (*httptest.Server, *[][]byte) {
	t.Helper()
	var created [][]byte
	var deleted []string
	_ = deleted
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			created = append(created, b)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"intent-1","state":"inProgress"}`))
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"state":"` + state + `"}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, &created
}

func gw(t *testing.T, intentURL string) *httptest.Server {
	t.Helper()
	g := New(Config{IntentURL: intentURL, Profiles: []Profile{
		{Name: "QOS_E", MaxLatencyMs: 20, PromQL: "slice_latency", Sst: 1, Sd: "010203", Dnn: "internet"}}})
	ts := httptest.NewServer(g.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/quality-on-demand/v0"

func TestSessionMapsToIntent(t *testing.T) {
	io_, created := fakeIntentOss(t, "degraded")
	ts := gw(t, io_.URL)
	resp, err := http.Post(ts.URL+base+"/sessions", "application/json",
		bytes.NewReader([]byte(`{"device":"+491700000001","qosProfile":"QOS_E"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	if resp.StatusCode != 201 || s["qosStatus"] != "AVAILABLE" {
		t.Fatalf("create: %d %v", resp.StatusCode, s)
	}
	if len(*created) != 1 || !bytes.Contains((*created)[0], []byte(`"value":20`)) ||
		!bytes.Contains((*created)[0], []byte("networkKpi")) {
		t.Fatalf("intent body wrong: %s", (*created)[0])
	}
	// Degraded intent reflects as UNAVAILABLE.
	gr, _ := http.Get(ts.URL + base + "/sessions/" + s["sessionId"].(string))
	var s2 map[string]interface{}
	_ = json.NewDecoder(gr.Body).Decode(&s2)
	gr.Body.Close()
	if s2["qosStatus"] != "UNAVAILABLE" {
		t.Fatalf("degraded mapping: %v", s2["qosStatus"])
	}
	// Delete removes session (and backing intent, best effort).
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+base+"/sessions/"+s["sessionId"].(string), nil)
	dr, _ := http.DefaultClient.Do(req)
	dr.Body.Close()
	if dr.StatusCode != 204 {
		t.Fatalf("delete: %d", dr.StatusCode)
	}
}

func TestUnknownProfileRejected(t *testing.T) {
	io_, created := fakeIntentOss(t, "fulfilled")
	ts := gw(t, io_.URL)
	resp, _ := http.Post(ts.URL+base+"/sessions", "application/json",
		bytes.NewReader([]byte(`{"device":"x","qosProfile":"QOS_UNKNOWN"}`)))
	resp.Body.Close()
	if resp.StatusCode != 400 || len(*created) != 0 {
		t.Fatalf("unknown profile: %d created=%d", resp.StatusCode, len(*created))
	}
}
