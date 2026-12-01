package anomaly

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"
)

// promScript serves /api/v1/query_range from a per-poll script:
// script[promql] is the list of result sets, one per poll.
type promScript struct {
	mu     sync.Mutex
	polls  map[string]int
	script map[string][][]map[string]interface{} // promql → poll → results
}

func (p *promScript) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query_range" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query().Get("query")
		p.mu.Lock()
		i := p.polls[q]
		p.polls[q]++
		rounds := p.script[q]
		var results []map[string]interface{}
		if i < len(rounds) {
			results = rounds[i]
		}
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"data":   map[string]interface{}{"resultType": "matrix", "result": results},
		})
	}
}

func result(labels map[string]string, v float64) map[string]interface{} {
	return map[string]interface{}{
		"metric": labels,
		"values": []interface{}{[]interface{}{float64(1756339200), fmt.Sprintf("%g", v)}},
	}
}

// mnsCapture records every alarm POST body.
type mnsCapture struct {
	mu     sync.Mutex
	bodies []map[string]interface{}
	paths  []string
}

func (m *mnsCapture) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s", r.Method)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("alarm body decode: %v", err)
		}
		m.mu.Lock()
		m.bodies = append(m.bodies, body)
		m.paths = append(m.paths, r.URL.Path)
		m.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}
}

func (m *mnsCapture) snapshot() ([]map[string]interface{}, []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]map[string]interface{}{}, m.bodies...), append([]string{}, m.paths...)
}

func TestPollerPostsExactFaultMnSAlarmAndClears(t *testing.T) {
	const promql = "rate(mmt_amf_registration_failures_total[1m])"
	// Flat 1.0 baseline (two seasons of 4), a 3-poll excursion to 9.0,
	// then recovery. Zero-spread baseline clips z at 2×threshold = 8
	// → deterministic CRITICAL alarm text.
	rounds := [][]map[string]interface{}{}
	values := []float64{1, 1, 1, 1, 1, 1, 1, 1, 9, 9, 9, 1, 1}
	for _, v := range values {
		rounds = append(rounds, []map[string]interface{}{result(map[string]string{}, v)})
	}
	prom := &promScript{polls: map[string]int{}, script: map[string][][]map[string]interface{}{promql: rounds}}
	promSrv := httptest.NewServer(prom.handler(t))
	defer promSrv.Close()
	mns := &mnsCapture{}
	mnsSrv := httptest.NewServer(mns.handler(t))
	defer mnsSrv.Close()

	p := NewPoller(PollerConfig{
		PromURL:  promSrv.URL,
		MnSURL:   mnsSrv.URL,
		Interval: 15 * time.Second,
		Queries:  []Query{{Name: "amf_registration_failure_rate", PromQL: promql}},
		Detector: DetectorConfig{SeasonLength: 4, ZThreshold: 4, MinBreaches: 2, ClearWindows: 2},
	})
	for range values {
		p.PollOnce(context.Background())
	}

	bodies, paths := mns.snapshot()
	if len(bodies) != 2 {
		t.Fatalf("want exactly 2 alarms (RAISE + CLEAR), got %d: %+v", len(bodies), bodies)
	}
	for _, path := range paths {
		if path != "/3GPPManagement/FaultMnS/alarms" {
			t.Fatalf("alarm posted to %q, want /3GPPManagement/FaultMnS/alarms", path)
		}
	}
	wantRaise := map[string]interface{}{
		"alarmedObjectClass":    "NetworkFunction",
		"alarmedObjectInstance": "amf", // derived from the metric name
		"probableCause":         "thresholdCrossed",
		"perceivedSeverity":     "CRITICAL", // z clipped to 2× threshold
		"specificProblem":       "amf_registration_failure_rate anomalous over 30s (z=8.00)",
	}
	if !reflect.DeepEqual(bodies[0], wantRaise) {
		t.Fatalf("raise alarm JSON:\n got %+v\nwant %+v", bodies[0], wantRaise)
	}
	wantClear := map[string]interface{}{
		"alarmedObjectClass":    "NetworkFunction",
		"alarmedObjectInstance": "amf",
		"probableCause":         "thresholdCrossed",
		"perceivedSeverity":     "CLEARED",
		"specificProblem":       "amf_registration_failure_rate returned to baseline (z=0.00)",
	}
	if !reflect.DeepEqual(bodies[1], wantClear) {
		t.Fatalf("clear alarm JSON:\n got %+v\nwant %+v", bodies[1], wantClear)
	}

	// Read side: /api/mda/series + /api/mda/anomalies, sibling style.
	mux := http.NewServeMux()
	p.Register(mux)
	api := httptest.NewServer(mux)
	defer api.Close()

	var series []SeriesState
	getJSON(t, api.URL+"/api/mda/series", &series)
	if len(series) != 1 || series[0].Series != "amf_registration_failure_rate" ||
		series[0].Anomalous || series[0].Samples != len(values) {
		t.Fatalf("series read side wrong: %+v", series)
	}
	var recent []Anomaly
	getJSON(t, api.URL+"/api/mda/anomalies", &recent)
	if len(recent) != 2 || recent[0].Kind != Cleared || recent[1].Kind != Raised {
		t.Fatalf("anomalies read side wrong (newest first): %+v", recent)
	}
	if !recent[0].AlarmPosted || !recent[1].AlarmPosted {
		t.Fatalf("alarmPosted not recorded: %+v", recent)
	}
}

func TestPollerSeverityMajorBelowDoubleThreshold(t *testing.T) {
	const promql = "mmt_nf_saturation_ratio"
	// Alternating 1.0/1.2 baseline → median 1.1, MAD 0.1, so a 2.0
	// excursion sits between threshold and 2× threshold → MAJOR.
	rounds := [][]map[string]interface{}{}
	values := []float64{1.0, 1.2, 1.0, 1.2, 1.0, 1.2, 1.0, 1.2, 2.0, 2.0}
	for _, v := range values {
		rounds = append(rounds, []map[string]interface{}{result(map[string]string{"nf": "smf"}, v)})
	}
	prom := &promScript{polls: map[string]int{}, script: map[string][][]map[string]interface{}{promql: rounds}}
	promSrv := httptest.NewServer(prom.handler(t))
	defer promSrv.Close()
	mns := &mnsCapture{}
	mnsSrv := httptest.NewServer(mns.handler(t))
	defer mnsSrv.Close()

	p := NewPoller(PollerConfig{
		PromURL: promSrv.URL, MnSURL: mnsSrv.URL, Interval: 15 * time.Second,
		Queries:  []Query{{Name: "nf_saturation_ratio", PromQL: promql}},
		Detector: DetectorConfig{SeasonLength: 4, ZThreshold: 4, MinBreaches: 2, ClearWindows: 2},
	})
	for range values {
		p.PollOnce(context.Background())
	}
	bodies, _ := mns.snapshot()
	if len(bodies) != 1 {
		t.Fatalf("want 1 alarm, got %+v", bodies)
	}
	if bodies[0]["perceivedSeverity"] != "MAJOR" {
		t.Fatalf("severity %v, want MAJOR", bodies[0]["perceivedSeverity"])
	}
	// NF comes from the series' nf label, not the metric prefix.
	if bodies[0]["alarmedObjectInstance"] != "smf" {
		t.Fatalf("objectInstance %v, want smf (from nf label)", bodies[0]["alarmedObjectInstance"])
	}
}

func TestPollerClearsPerNFOnlyWhenLastSeriesRecovers(t *testing.T) {
	const promql = "rate(mmt_smf_pdu_session_establishment_failures_total[1m])"
	// Two label-distinct series of the same NF go anomalous; the
	// correlated alarm must clear only when the second one recovers.
	podA := []float64{1, 1, 1, 1, 1, 1, 1, 1, 9, 9, 9, 1, 1, 1, 1}
	podB := []float64{1, 1, 1, 1, 1, 1, 1, 1, 9, 9, 9, 9, 9, 1, 1}
	rounds := [][]map[string]interface{}{}
	for i := range podA {
		rounds = append(rounds, []map[string]interface{}{
			result(map[string]string{"pod": "a"}, podA[i]),
			result(map[string]string{"pod": "b"}, podB[i]),
		})
	}
	prom := &promScript{polls: map[string]int{}, script: map[string][][]map[string]interface{}{promql: rounds}}
	promSrv := httptest.NewServer(prom.handler(t))
	defer promSrv.Close()
	mns := &mnsCapture{}
	mnsSrv := httptest.NewServer(mns.handler(t))
	defer mnsSrv.Close()

	p := NewPoller(PollerConfig{
		PromURL: promSrv.URL, MnSURL: mnsSrv.URL, Interval: 15 * time.Second,
		Queries:  []Query{{Name: "smf_pdu_establishment_failure_rate", PromQL: promql}},
		Detector: DetectorConfig{SeasonLength: 4, ZThreshold: 4, MinBreaches: 2, ClearWindows: 2},
	})
	for range podA {
		p.PollOnce(context.Background())
	}
	bodies, _ := mns.snapshot()
	// Two raises (correlated by MnS on objectInstance+probableCause),
	// exactly ONE clear, and it must be the final alarm.
	var raises, clears int
	for _, b := range bodies {
		if b["perceivedSeverity"] == "CLEARED" {
			clears++
		} else {
			raises++
		}
		if b["alarmedObjectInstance"] != "smf" {
			t.Fatalf("objectInstance %v, want smf", b["alarmedObjectInstance"])
		}
	}
	if raises != 2 || clears != 1 {
		t.Fatalf("raises=%d clears=%d, want 2/1: %+v", raises, clears, bodies)
	}
	if bodies[len(bodies)-1]["perceivedSeverity"] != "CLEARED" {
		t.Fatalf("CLEARED must be last: %+v", bodies)
	}
}

func getJSON(t *testing.T, url string, into interface{}) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		t.Fatalf("GET %s decode: %v", url, err)
	}
}
