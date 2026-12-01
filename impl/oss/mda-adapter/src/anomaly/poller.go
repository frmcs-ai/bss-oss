// Poller: drives the Tier A detector from the Prometheus range API and
// turns raise/clear decisions into FaultMnS alarms
// (POST {MnSURL}/3GPPManagement/FaultMnS/alarms). The MnS layer
// correlates on (alarmedObjectInstance, probableCause) and fans every
// alarm out as TMF688 — so this poller posts alarms and nothing else:
// no direct TMF688 emit, and structurally no way to touch the AMF
// congestion governor or any NF.
package anomaly

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Query is one watched range query.
type Query struct {
	Name   string `yaml:"name" json:"name"`
	PromQL string `yaml:"promql" json:"promql"`
	// NF names the alarmed object instance. Empty = derive per result
	// series: the series' `nf` label if present, else the mmt_<nf>_
	// metric-name prefix, else "core".
	NF string `yaml:"nf" json:"nf,omitempty"`
}

// DefaultQueries is the §1.1 KPI set from the design note.
func DefaultQueries() []Query {
	return []Query{
		{Name: "amf_registration_failure_rate", PromQL: "rate(mmt_amf_registration_failures_total[1m])"},
		{Name: "smf_establish_leg_p99", PromQL: "histogram_quantile(0.99, sum by (le) (rate(mmt_smf_establish_leg_seconds_bucket[5m])))"},
		{Name: "smf_pdu_establishment_failure_rate", PromQL: "rate(mmt_smf_pdu_session_establishment_failures_total[1m])"},
		{Name: "nf_saturation_ratio", PromQL: "mmt_nf_saturation_ratio"},
		{Name: "amf_service_request_rate", PromQL: "rate(mmt_amf_service_request_attempts_total[1m])"},
	}
}

// Alarm is the FaultMnS wire shape (mns-northbound src/fault/fault.go
// subset — the fields a producer supplies on notify).
type Alarm struct {
	ObjectClass       string `json:"alarmedObjectClass"`
	ObjectInstance    string `json:"alarmedObjectInstance"`
	ProbableCause     string `json:"probableCause"`
	PerceivedSeverity string `json:"perceivedSeverity"`
	SpecificProblem   string `json:"specificProblem,omitempty"`
}

// The fixed alarm identity: correlation key half + object class.
const (
	ProbableCause = "thresholdCrossed"
	ObjectClass   = "NetworkFunction"
	AlarmPath     = "/3GPPManagement/FaultMnS/alarms"
)

// Anomaly is one recent raise/clear, as served on /api/mda/anomalies.
type Anomaly struct {
	Series          string    `json:"series"`
	NF              string    `json:"nf"`
	Kind            EventKind `json:"kind"`
	Z               float64   `json:"z"`
	Value           float64   `json:"value"`
	Severity        string    `json:"perceivedSeverity,omitempty"`
	SpecificProblem string    `json:"specificProblem,omitempty"`
	AlarmPosted     bool      `json:"alarmPosted"`
	Time            time.Time `json:"time"`
}

// PollerConfig wires the poller.
type PollerConfig struct {
	PromURL  string
	MnSURL   string // base URL of mns-northbound; "" = detect only, log alarms
	Interval time.Duration
	Queries  []Query
	Detector DetectorConfig
	// MaxRecent bounds the /api/mda/anomalies ring.
	MaxRecent int
	Logger    *slog.Logger
}

// Poller runs the loop.
type Poller struct {
	cfg    PollerConfig
	det    *Detector
	cli    *http.Client
	logger *slog.Logger

	mu         sync.RWMutex
	activeByNF map[string]map[string]bool // nf → anomalous series set
	recent     []Anomaly
}

// NewPoller builds the poller (and its detector).
func NewPoller(cfg PollerConfig) *Poller {
	if cfg.Interval <= 0 {
		cfg.Interval = 15 * time.Second // the design note's KPI resolution
	}
	if len(cfg.Queries) == 0 {
		cfg.Queries = DefaultQueries()
	}
	if cfg.MaxRecent <= 0 {
		cfg.MaxRecent = 256
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Poller{
		cfg: cfg, det: NewDetector(cfg.Detector),
		cli:    &http.Client{Timeout: 5 * time.Second},
		logger: logger, activeByNF: map[string]map[string]bool{},
	}
}

// Detector exposes the detector (read side).
func (p *Poller) Detector() *Detector { return p.det }

// Run polls until ctx is cancelled.
func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.PollOnce(ctx)
		}
	}
}

// PollOnce runs every query once and dispositions any events
// (exposed for tests).
func (p *Poller) PollOnce(ctx context.Context) {
	now := time.Now().UTC()
	for _, q := range p.cfg.Queries {
		results, err := p.rangeQuery(ctx, q.PromQL, now)
		if err != nil {
			p.logger.Warn("query skipped: evidence unavailable", "query", q.Name, "err", err)
			continue
		}
		for _, r := range results {
			key := seriesKey(q.Name, r.labels)
			ev := p.det.Observe(key, r.t, r.v)
			if ev != nil {
				p.disposition(ctx, q, r.labels, *ev)
			}
		}
	}
}

// disposition turns a detector event into a FaultMnS alarm. Alarms
// correlate per NF on (objectInstance, probableCause): a second
// anomalous series on the same NF re-notifies the same alarm, and
// CLEARED is posted only when the last anomalous series of that NF
// returns to baseline.
func (p *Poller) disposition(ctx context.Context, q Query, labels map[string]string, ev Event) {
	nf := p.nfFor(q, labels)
	window := time.Duration(p.det.Config().MinBreaches) * p.cfg.Interval
	an := Anomaly{Series: ev.Series, NF: nf, Kind: ev.Kind, Z: ev.Z, Value: ev.Value, Time: ev.Time}

	p.mu.Lock()
	set := p.activeByNF[nf]
	if set == nil {
		set = map[string]bool{}
		p.activeByNF[nf] = set
	}
	var alarm *Alarm
	switch ev.Kind {
	case Raised:
		set[ev.Series] = true
		sev := "MAJOR"
		if ev.Z >= 2*p.det.Config().ZThreshold || ev.Z <= -2*p.det.Config().ZThreshold {
			sev = "CRITICAL"
		}
		an.Severity = sev
		an.SpecificProblem = fmt.Sprintf("%s anomalous over %s (z=%.2f)", ev.Series, window, ev.Z)
		alarm = &Alarm{ObjectClass: ObjectClass, ObjectInstance: nf,
			ProbableCause: ProbableCause, PerceivedSeverity: sev, SpecificProblem: an.SpecificProblem}
	case Cleared:
		delete(set, ev.Series)
		if len(set) == 0 {
			an.Severity = "CLEARED"
			an.SpecificProblem = fmt.Sprintf("%s returned to baseline (z=%.2f)", ev.Series, ev.Z)
			alarm = &Alarm{ObjectClass: ObjectClass, ObjectInstance: nf,
				ProbableCause: ProbableCause, PerceivedSeverity: "CLEARED", SpecificProblem: an.SpecificProblem}
		}
	}
	p.mu.Unlock()

	if alarm != nil {
		an.AlarmPosted = p.postAlarm(ctx, *alarm)
	}
	p.logger.Info("anomaly disposition", "series", ev.Series, "nf", nf,
		"kind", ev.Kind, "z", ev.Z, "alarmPosted", an.AlarmPosted)

	p.mu.Lock()
	p.recent = append(p.recent, an)
	if len(p.recent) > p.cfg.MaxRecent {
		p.recent = p.recent[len(p.recent)-p.cfg.MaxRecent:]
	}
	p.mu.Unlock()
}

func (p *Poller) postAlarm(ctx context.Context, a Alarm) bool {
	if p.cfg.MnSURL == "" {
		p.logger.Warn("no MnS URL configured, alarm not posted", "objectInstance", a.ObjectInstance,
			"perceivedSeverity", a.PerceivedSeverity, "specificProblem", a.SpecificProblem)
		return false
	}
	body, _ := json.Marshal(a)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.cfg.MnSURL+AlarmPath, bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.cli.Do(req)
	if err != nil {
		p.logger.Warn("alarm post failed", "err", err)
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		p.logger.Warn("alarm post rejected", "status", resp.StatusCode)
		return false
	}
	return true
}

var nfFromMetric = regexp.MustCompile(`mmt_([a-z0-9]+)_`)

// nfFor names the alarmed object instance for a result series.
func (p *Poller) nfFor(q Query, labels map[string]string) string {
	if q.NF != "" {
		return q.NF
	}
	if nf := labels["nf"]; nf != "" {
		return nf
	}
	if m := nfFromMetric.FindStringSubmatch(q.PromQL); m != nil && m[1] != "nf" {
		return m[1]
	}
	return "core"
}

// seriesKey is stable per (query, label set).
func seriesKey(name string, labels map[string]string) string {
	if len(labels) == 0 {
		return name
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if k == "__name__" {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return name
	}
	sort.Strings(keys)
	out := name + "{"
	for i, k := range keys {
		if i > 0 {
			out += ","
		}
		out += k + "=" + labels[k]
	}
	return out + "}"
}

type rangeResult struct {
	labels map[string]string
	t      time.Time
	v      float64
}

// rangeQuery hits /api/v1/query_range for the last interval and keeps
// the newest point of each result series.
func (p *Poller) rangeQuery(ctx context.Context, promql string, now time.Time) ([]rangeResult, error) {
	q := url.Values{}
	q.Set("query", promql)
	q.Set("start", strconv.FormatInt(now.Add(-p.cfg.Interval).Unix(), 10))
	q.Set("end", strconv.FormatInt(now.Unix(), 10))
	q.Set("step", strconv.FormatFloat(p.cfg.Interval.Seconds(), 'f', -1, 64))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		p.cfg.PromURL+"/api/v1/query_range?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prom status %d", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Values [][2]interface{}  `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Status != "success" {
		return nil, fmt.Errorf("prom decode: %v", err)
	}
	results := make([]rangeResult, 0, len(out.Data.Result))
	for _, r := range out.Data.Result {
		if len(r.Values) == 0 {
			continue
		}
		last := r.Values[len(r.Values)-1]
		ts, _ := last[0].(float64)
		raw, _ := last[1].(string)
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		results = append(results, rangeResult{labels: r.Metric,
			t: time.Unix(int64(ts), 0).UTC(), v: v})
	}
	return results, nil
}

// Register mounts the read-side API on a mux (sibling handler style).
func (p *Poller) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/mda/series", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, p.det.Snapshot())
	})
	mux.HandleFunc("/api/mda/anomalies", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.RLock()
		out := make([]Anomaly, len(p.recent))
		// Newest first.
		for i, a := range p.recent {
			out[len(out)-1-i] = a
		}
		p.mu.RUnlock()
		writeJSON(w, out)
	})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
