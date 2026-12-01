// Package core is the MDA adapter (TS 28.104 flavour): it computes
// analytics reports from the studio's actual measurement source
// (Prometheus, TS 28.552 counters → 28.554 KPIs) on an interval and
// publishes MdaReportEvents on the spine. Capabilities are explicit
// PromQL — same design honesty as intent expectations: no hidden
// KPI→query translation table.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Capability is one MDA analytics capability.
type Capability struct {
	Name   string `yaml:"name" json:"name"`     // e.g. SliceLoadAnalytics
	PromQL string `yaml:"promql" json:"promql"` // instant query, one sample
	// Degraded marks a report degraded when the sample crosses the
	// threshold in the given direction ("gte"|"lte"; "" = report-only).
	Operator  string  `yaml:"operator" json:"operator,omitempty"`
	Threshold float64 `yaml:"threshold" json:"threshold,omitempty"`
}

// Report is one MDA output (TS 28.104 MDAReport flavour).
type Report struct {
	Capability string    `json:"mdaType"`
	Value      float64   `json:"value"`
	NoData     bool      `json:"noData,omitempty"`
	Degraded   bool      `json:"degraded,omitempty"`
	Timestamp  time.Time `json:"timeStamp"`
}

// Config for the adapter.
type Config struct {
	PrometheusURL string
	Interval      time.Duration
	Capabilities  []Capability
	Logger        *slog.Logger
}

// Adapter runs the report loop.
type Adapter struct {
	cfg     Config
	emitter *events.Emitter
	cli     *http.Client
	logger  *slog.Logger

	mu     sync.RWMutex
	latest map[string]Report
}

// New builds the adapter.
func New(cfg Config, emitter *events.Emitter) *Adapter {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Minute
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Adapter{cfg: cfg, emitter: emitter, cli: &http.Client{Timeout: 5 * time.Second},
		logger: logger, latest: map[string]Report{}}
}

// Run computes reports until ctx is cancelled.
func (a *Adapter) Run(ctx context.Context) {
	ticker := time.NewTicker(a.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.SweepOnce(ctx)
		}
	}
}

// SweepOnce computes every capability once (exposed for tests).
func (a *Adapter) SweepOnce(ctx context.Context) []Report {
	out := make([]Report, 0, len(a.cfg.Capabilities))
	for _, cap := range a.cfg.Capabilities {
		rep := Report{Capability: cap.Name, Timestamp: time.Now().UTC()}
		v, noData, err := a.query(ctx, cap.PromQL)
		if err != nil {
			a.logger.Warn("capability skipped: evidence unavailable", "capability", cap.Name, "err", err)
			continue
		}
		rep.Value, rep.NoData = v, noData
		if !noData && cap.Operator != "" {
			if (cap.Operator == "gte" && v >= cap.Threshold) || (cap.Operator == "lte" && v <= cap.Threshold) {
				rep.Degraded = true
			}
		}
		a.mu.Lock()
		a.latest[cap.Name] = rep
		a.mu.Unlock()
		a.emitter.Emit(ctx, "MdaReportEvent."+cap.Name, rep)
		out = append(out, rep)
	}
	return out
}

// Handler serves the latest reports (MnS-flavoured read side).
func (a *Adapter) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/MdaReports", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.RLock()
		out := make([]Report, 0, len(a.latest))
		for _, r := range a.latest {
			out = append(out, r)
		}
		a.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

func (a *Adapter) query(ctx context.Context, promql string) (float64, bool, error) {
	u := a.cfg.PrometheusURL + "/api/v1/query?query=" + url.QueryEscape(promql)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := a.cli.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("prom status %d", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Value [2]interface{} `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Status != "success" {
		return 0, false, fmt.Errorf("prom decode: %v", err)
	}
	if len(out.Data.Result) == 0 {
		return 0, true, nil
	}
	raw, _ := out.Data.Result[0].Value[1].(string)
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false, err
	}
	return v, false, nil
}
