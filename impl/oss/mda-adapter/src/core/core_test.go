package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

func promFake(t *testing.T, value string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if value == "" {
			_, _ = w.Write([]byte(`{"status":"success","data":{"result":[]}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"data":   map[string]interface{}{"result": []map[string]interface{}{{"value": []interface{}{0, value}}}},
		})
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestSweepComputesAndFlagsDegraded(t *testing.T) {
	a := New(Config{
		PrometheusURL: promFake(t, "0.92").URL,
		Capabilities: []Capability{
			{Name: "SliceLoadAnalytics", PromQL: "q", Operator: "gte", Threshold: 0.9},
		},
	}, events.New("", "mda-adapter", time.Second, nil))
	reps := a.SweepOnce(context.Background())
	if len(reps) != 1 || !reps[0].Degraded || reps[0].Value != 0.92 {
		t.Fatalf("report wrong: %+v", reps)
	}
	// Latest served on the read side.
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	resp, _ := http.Get(srv.URL + "/MdaReports")
	var out []Report
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out) != 1 || out[0].Capability != "SliceLoadAnalytics" {
		t.Fatalf("read side wrong: %+v", out)
	}
}

func TestNoDataSurfacedNotDegraded(t *testing.T) {
	a := New(Config{
		PrometheusURL: promFake(t, "").URL,
		Capabilities:  []Capability{{Name: "X", PromQL: "q", Operator: "gte", Threshold: 1}},
	}, events.New("", "mda-adapter", time.Second, nil))
	reps := a.SweepOnce(context.Background())
	if len(reps) != 1 || !reps[0].NoData || reps[0].Degraded {
		t.Fatalf("no-data handling wrong: %+v", reps)
	}
}
