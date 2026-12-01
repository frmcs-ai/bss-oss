package north

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/fault"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/nrm"
)

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	em := events.New("", "mns-northbound", time.Second, nil)
	srv := NewServer(Config{Provisioning: true, Fault: true, Performance: true},
		nrm.NewStore(), fault.New(fault.Config{MaxAlarms: 3}, em), em)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/3GPPManagement"

// TestIntentOssBindingRoundTrip drives the exact URL shape intent-oss
// uses: PUT {mns}/ProvMnS/IntentExpectation/{intent}--{exp}.
func TestIntentOssBindingRoundTrip(t *testing.T) {
	ts := newTest(t)
	url := ts.URL + base + "/ProvMnS/IntentExpectation/intent-1--e2"
	body := []byte(`{"intentRef":"intent-1","expectationId":"e2","kpi":"e2eLatency","target":{"operator":"lte","value":20}}`)

	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("first PUT status %d, want 201", resp.StatusCode)
	}
	// Idempotent re-PUT (the loop's re-assert) answers 200.
	req2, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	resp2, _ := http.DefaultClient.Do(req2)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("re-PUT status %d, want 200", resp2.StatusCode)
	}

	gr, _ := http.Get(url)
	var moi struct {
		ClassName  string          `json:"className"`
		Attributes json.RawMessage `json:"attributes"`
	}
	_ = json.NewDecoder(gr.Body).Decode(&moi)
	gr.Body.Close()
	if moi.ClassName != "IntentExpectation" || !bytes.Contains(moi.Attributes, []byte("e2eLatency")) {
		t.Fatalf("MOI wrong: %+v", moi)
	}

	dreq, _ := http.NewRequest(http.MethodDelete, url, nil)
	dresp, _ := http.DefaultClient.Do(dreq)
	dresp.Body.Close()
	if dresp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", dresp.StatusCode)
	}
	gr2, _ := http.Get(url)
	gr2.Body.Close()
	if gr2.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: %d", gr2.StatusCode)
	}
}

func TestPutMOIRejectsNonJSON(t *testing.T) {
	ts := newTest(t)
	req, _ := http.NewRequest(http.MethodPut, ts.URL+base+"/ProvMnS/X/1", bytes.NewReader([]byte("not-json")))
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", resp.StatusCode)
	}
}

func alarmBody(instance, cause, sev string) []byte {
	b, _ := json.Marshal(map[string]string{
		"alarmedObjectClass":    "GNBDUFunction",
		"alarmedObjectInstance": instance,
		"probableCause":         cause,
		"perceivedSeverity":     sev,
	})
	return b
}

func TestAlarmLifecycle(t *testing.T) {
	ts := newTest(t)
	post := func(b []byte) (int, map[string]interface{}) {
		resp, err := http.Post(ts.URL+base+"/FaultMnS/alarms", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		return resp.StatusCode, out
	}

	code, out := post(alarmBody("du-1", "linkDown", "MAJOR"))
	if code != http.StatusCreated || out["ackState"] != "UNACKNOWLEDGED" {
		t.Fatalf("notify: %d %v", code, out)
	}
	alarmID := out["alarmId"].(string)

	// Re-notification updates severity, correlating on instance+cause.
	_, out2 := post(alarmBody("du-1", "linkDown", "CRITICAL"))
	if out2["alarmId"] != alarmID || out2["perceivedSeverity"] != "CRITICAL" {
		t.Fatalf("correlation failed: %v", out2)
	}

	// Filtered list.
	lr, _ := http.Get(ts.URL + base + "/FaultMnS/alarms?perceivedSeverity=CRITICAL")
	var list []map[string]interface{}
	_ = json.NewDecoder(lr.Body).Decode(&list)
	lr.Body.Close()
	if len(list) != 1 {
		t.Fatalf("filter wrong: %v", list)
	}

	// Ack.
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+base+"/FaultMnS/alarms/"+alarmID, nil)
	ar, _ := http.DefaultClient.Do(req)
	var acked map[string]interface{}
	_ = json.NewDecoder(ar.Body).Decode(&acked)
	ar.Body.Close()
	if acked["ackState"] != "ACKNOWLEDGED" {
		t.Fatalf("ack failed: %v", acked)
	}

	// Bad severity rejected.
	code, _ = post(alarmBody("du-2", "x", "SEVERE"))
	if code != http.StatusBadRequest {
		t.Fatalf("bad severity: %d", code)
	}
}

func TestAlarmRingEviction(t *testing.T) {
	ts := newTest(t) // MaxAlarms: 3
	for _, inst := range []string{"a", "b", "c", "d"} {
		resp, _ := http.Post(ts.URL+base+"/FaultMnS/alarms", "application/json",
			bytes.NewReader(alarmBody(inst, "linkDown", "MINOR")))
		resp.Body.Close()
	}
	lr, _ := http.Get(ts.URL + base + "/FaultMnS/alarms")
	var list []map[string]interface{}
	_ = json.NewDecoder(lr.Body).Decode(&list)
	lr.Body.Close()
	if len(list) != 3 || list[0]["alarmedObjectInstance"] == "a" {
		t.Fatalf("ring eviction wrong (len=%d first=%v)", len(list), list[0])
	}
}

func TestAlarmSubscriptionFanOut(t *testing.T) {
	got := make(chan []byte, 2)
	cb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		got <- buf.Bytes()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer cb.Close()

	ts := newTest(t)
	sr, err := http.Post(ts.URL+base+"/FaultMnS/subscriptions", "application/json",
		bytes.NewReader([]byte(`{"consumerReference": "`+cb.URL+`"}`)))
	if err != nil {
		t.Fatal(err)
	}
	sr.Body.Close()
	if sr.StatusCode != http.StatusCreated {
		t.Fatalf("subscribe status %d", sr.StatusCode)
	}

	resp, _ := http.Post(ts.URL+base+"/FaultMnS/alarms", "application/json",
		bytes.NewReader(alarmBody("du-9", "powerLoss", "CRITICAL")))
	resp.Body.Close()

	select {
	case body := <-got:
		if !bytes.Contains(body, []byte("powerLoss")) {
			t.Fatalf("unexpected notification: %s", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no alarm notification received")
	}
}

func TestPerfMnSDeclaredUnimplemented(t *testing.T) {
	ts := newTest(t)
	resp, _ := http.Get(ts.URL + base + "/PerfMnS/measJobs")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("status %d, want 501", resp.StatusCode)
	}
}
