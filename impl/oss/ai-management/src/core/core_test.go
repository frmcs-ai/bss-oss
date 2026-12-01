package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

const base = "/tmf-api/aiManagement/v4"

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, events.New("", "ai-management", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func call(t *testing.T, ts *httptest.Server, method, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, ts.URL+base+path, bytes.NewReader(raw))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func TestGovernanceGateBlocksUngovernedServing(t *testing.T) {
	ts := newTest(t)
	_, m := call(t, ts, http.MethodPost, "/aiModel", map[string]string{"name": "predictor", "purpose": "intent-degradation-prediction"})
	id := m["id"].(string)

	call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{"lifecycleState": "training"})
	call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{"lifecycleState": "validated"})

	// No canvas, no metrics → gate refuses serving.
	code, out := call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{
		"lifecycleState": "serving", "inferenceEndpoint": "http://predictor:8080"})
	if code != http.StatusConflict {
		t.Fatalf("ungoverned serving: %d %v, want 409", code, out)
	}

	// With canvas + metrics it serves.
	code, out = call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{
		"lifecycleState": "serving", "inferenceEndpoint": "http://predictor:8080",
		"aiCanvasRef":       "impl/oss/intent-oss/ai-canvas.md",
		"validationMetrics": map[string]float64{"precision": 0.93, "recall": 0.88}})
	if code != http.StatusOK || out["lifecycleState"] != "serving" {
		t.Fatalf("governed serving: %d %v", code, out)
	}
}

func TestDemotionClearsEndpointAndRequiresReason(t *testing.T) {
	ts := newTest(t)
	_, m := call(t, ts, http.MethodPost, "/aiModel", map[string]string{"name": "p", "purpose": "x"})
	id := m["id"].(string)
	for _, st := range []map[string]interface{}{
		{"lifecycleState": "training"},
		{"lifecycleState": "validated"},
		{"lifecycleState": "serving", "inferenceEndpoint": "http://p:1", "aiCanvasRef": "c.md",
			"validationMetrics": map[string]float64{"f1": 0.9}},
	} {
		call(t, ts, http.MethodPatch, "/aiModel/"+id, st)
	}
	if code, _ := call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{"lifecycleState": "demoted"}); code != http.StatusBadRequest {
		t.Fatalf("demotion without reason: %d, want 400", code)
	}
	code, out := call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{
		"lifecycleState": "demoted", "stateReason": "drift beyond threshold"})
	if code != http.StatusOK || out["inferenceEndpoint"] != nil {
		t.Fatalf("demotion: %d endpoint=%v (must be cleared)", code, out["inferenceEndpoint"])
	}
	// Retrain path is open; skipping states is not.
	if code, _ := call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{"lifecycleState": "serving"}); code != http.StatusConflict {
		t.Fatalf("demoted→serving must be illegal: %d", code)
	}
	if code, _ := call(t, ts, http.MethodPatch, "/aiModel/"+id, map[string]interface{}{"lifecycleState": "training"}); code != http.StatusOK {
		t.Fatalf("demoted→training (retrain): %d", code)
	}
}
