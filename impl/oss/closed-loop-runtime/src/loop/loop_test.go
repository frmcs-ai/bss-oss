package loop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeIncidents struct {
	mu     sync.Mutex
	raised []map[string]interface{}
}

func (f *fakeIncidents) server(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var inc map[string]interface{}
		_ = json.Unmarshal(body, &inc)
		f.mu.Lock()
		f.raised = append(f.raised, inc)
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"inc-1"}`))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func (f *fakeIncidents) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.raised)
}

func deliver(t *testing.T, rt *Runtime, eventType string, payload interface{}) {
	t.Helper()
	raw, _ := json.Marshal(map[string]interface{}{
		"eventId": "ev-1", "eventType": eventType, "source": "test", "event": payload})
	srv := httptest.NewServer(rt.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/callback", "application/json", ioReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("callback status %d", resp.StatusCode)
	}
}

func ioReader(b []byte) *readerCloser { return &readerCloser{b: b} }

type readerCloser struct{ b []byte }

func (r *readerCloser) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for !cond() {
		select {
		case <-deadline:
			t.Fatal("condition not met in time")
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func TestCriticalAlarmRaisesIncident(t *testing.T) {
	inc := &fakeIncidents{}
	rt := New(Config{IncidentURL: inc.server(t).URL})
	deliver(t, rt, "AlarmEvent", map[string]string{"alarmId": "alarm-1", "perceivedSeverity": "CRITICAL"})
	waitFor(t, func() bool { return inc.count() == 1 })
	if inc.raised[0]["sourceRef"] != "alarm-1" || inc.raised[0]["category"] != "alarm" {
		t.Fatalf("incident wrong: %v", inc.raised[0])
	}
}

func TestMinorAlarmBelowThresholdIgnored(t *testing.T) {
	inc := &fakeIncidents{}
	rt := New(Config{IncidentURL: inc.server(t).URL})
	deliver(t, rt, "AlarmEvent", map[string]string{"alarmId": "alarm-2", "perceivedSeverity": "MINOR"})
	time.Sleep(300 * time.Millisecond)
	if inc.count() != 0 {
		t.Fatalf("minor alarm must not ticket: %v", inc.raised)
	}
}

func TestDriftAndEscalationRaise(t *testing.T) {
	inc := &fakeIncidents{}
	rt := New(Config{IncidentURL: inc.server(t).URL})
	deliver(t, rt, "ProvisioningDriftEvent", map[string]string{"resourceFunctionId": "rf-9", "supi": "imsi-1"})
	deliver(t, rt, "IntentEscalationEvent", map[string]string{"intentId": "intent-7"})
	waitFor(t, func() bool { return inc.count() == 2 })
	refs := map[string]bool{}
	for _, r := range inc.raised {
		refs[r["sourceRef"].(string)] = true
	}
	if !refs["rf-9"] || !refs["intent-7"] {
		t.Fatalf("sourceRefs wrong: %v", refs)
	}
}

func TestUnmatchedEventIgnored(t *testing.T) {
	inc := &fakeIncidents{}
	rt := New(Config{IncidentURL: inc.server(t).URL})
	deliver(t, rt, "ServiceOrderCreateEvent", map[string]string{"id": "so-1"})
	time.Sleep(300 * time.Millisecond)
	if inc.count() != 0 {
		t.Fatal("informational events must not ticket")
	}
}
