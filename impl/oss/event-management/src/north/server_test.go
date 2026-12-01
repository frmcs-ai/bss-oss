package north

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/event-management/src/spine"
)

func newTest(t *testing.T, cfg spine.Config) *httptest.Server {
	t.Helper()
	srv, err := NewServer(Config{VesEnabled: true}, spine.New(cfg))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/tmf-api/event/v4"

func publish(t *testing.T, ts *httptest.Server, eventType string) int {
	t.Helper()
	b, _ := json.Marshal(map[string]interface{}{"eventType": eventType, "source": "test"})
	resp, err := http.Post(ts.URL+base+"/event", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestPublishSubscribeFilterDeliver(t *testing.T) {
	var alarmHits, allHits atomic.Int32
	alarmCb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		alarmHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer alarmCb.Close()
	allCb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer allCb.Close()

	ts := newTest(t, spine.Config{})
	sub := func(cb, query string) {
		b, _ := json.Marshal(map[string]string{"callback": cb, "query": query})
		resp, err := http.Post(ts.URL+base+"/hub", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("subscribe status %d", resp.StatusCode)
		}
	}
	sub(alarmCb.URL, "eventType=Alarm")
	sub(allCb.URL, "")

	if code := publish(t, ts, "AlarmEvent"); code != http.StatusCreated {
		t.Fatalf("publish status %d", code)
	}
	if code := publish(t, ts, "IntentStateChangeEvent"); code != http.StatusCreated {
		t.Fatalf("publish status %d", code)
	}

	deadline := time.After(3 * time.Second)
	for alarmHits.Load() < 1 || allHits.Load() < 2 {
		select {
		case <-deadline:
			t.Fatalf("delivery incomplete: alarm=%d all=%d", alarmHits.Load(), allHits.Load())
		case <-time.After(50 * time.Millisecond):
		}
	}
	if alarmHits.Load() != 1 {
		t.Fatalf("filter leaked: alarm subscriber got %d", alarmHits.Load())
	}
}

func TestReplayQuery(t *testing.T) {
	ts := newTest(t, spine.Config{})
	publish(t, ts, "AlarmEvent")
	publish(t, ts, "IntentStateChangeEvent")
	publish(t, ts, "AlarmClearedEvent")

	resp, _ := http.Get(ts.URL + base + "/event?eventType=Alarm")
	var out []map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out) != 2 {
		t.Fatalf("filtered replay wrong: %v", out)
	}
}

func TestBackpressure429WhenSaturated(t *testing.T) {
	ts := newTest(t, spine.Config{MaxEvents: 2, Retention: time.Hour})
	publish(t, ts, "E1")
	publish(t, ts, "E2")
	b, _ := json.Marshal(map[string]string{"eventType": "E3"})
	resp, _ := http.Post(ts.URL+base+"/event", "application/json", bytes.NewReader(b))
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429 (backpressure over loss)", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("429 must carry Retry-After")
	}
}

func TestParkAfterFailuresAnnouncesOnSpine(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer dead.Close()

	ts := newTest(t, spine.Config{
		DeliveryRetries: 1, DeliveryTimeout: 300 * time.Millisecond, ParkAfterFailures: 1,
	})
	b, _ := json.Marshal(map[string]string{"callback": dead.URL})
	sr, _ := http.Post(ts.URL+base+"/hub", "application/json", bytes.NewReader(b))
	sr.Body.Close()

	publish(t, ts, "AnythingEvent")

	deadline := time.After(5 * time.Second)
	for {
		resp, _ := http.Get(ts.URL + base + "/event?eventType=SubscriptionSuspended")
		var out []map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if len(out) == 1 {
			// Parked, and visible in the hub listing.
			hr, _ := http.Get(ts.URL + base + "/hub")
			var subs []map[string]interface{}
			_ = json.NewDecoder(hr.Body).Decode(&subs)
			hr.Body.Close()
			if len(subs) != 1 || subs[0]["parked"] != true {
				t.Fatalf("subscription not parked: %v", subs)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatal("no SubscriptionSuspendedEvent on the spine")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func vesEvent() []byte {
	return []byte(`{"event": {"commonEventHeader": {
	  "domain": "fault", "eventId": "f-1", "eventName": "Fault_LinkDown",
	  "lastEpochMicrosec": 1, "priority": "High", "reportingEntityName": "gnb-du-1",
	  "sequence": 1, "sourceName": "du-1", "startEpochMicrosec": 1, "version": "4.1",
	  "vesEventListenerVersion": "7.2.1"}}}`)
}

func TestVesValidWrappedOnSpine(t *testing.T) {
	ts := newTest(t, spine.Config{})
	resp, err := http.Post(ts.URL+"/eventListener/v7", "application/json", bytes.NewReader(vesEvent()))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || out["wrappedAs"] != "VES.fault" {
		t.Fatalf("ves ingest: %d %v", resp.StatusCode, out)
	}
	lr, _ := http.Get(ts.URL + base + "/event?eventType=VES.fault")
	var events []map[string]interface{}
	_ = json.NewDecoder(lr.Body).Decode(&events)
	lr.Body.Close()
	if len(events) != 1 || events[0]["source"] != "gnb-du-1" {
		t.Fatalf("wrapped event wrong: %v", events)
	}
}

func TestVesInvalidRejectedBySchema(t *testing.T) {
	ts := newTest(t, spine.Config{})
	// commonEventHeader missing required fields → draft-04 validation fails.
	bad := []byte(`{"event": {"commonEventHeader": {"domain": "fault"}}}`)
	resp, _ := http.Post(ts.URL+"/eventListener/v7", "application/json", bytes.NewReader(bad))
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400 (schema validation)", resp.StatusCode)
	}
	if out["reason"] != "VES schema validation failed" {
		t.Fatalf("wrong reason: %v", out)
	}
}
