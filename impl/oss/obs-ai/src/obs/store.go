// store.go — a bounded in-memory trace store. Spans arrive out of order and
// across services; the store groups them by trace id, assembles per-trace
// summaries (root service/op, duration, error count), and evicts the oldest
// traces past a cap. Deliberately in-memory + lossy (the "lean" backend) —
// wire-compatible with OTLP so a real Tempo can replace it later.
package obs

import (
	"sort"
	"sync"
	"time"
)

// Span is the flat internal representation of one OTLP span.
type Span struct {
	TraceID    string            `json:"traceId"`
	SpanID     string            `json:"spanId"`
	ParentID   string            `json:"parentSpanId,omitempty"`
	Name       string            `json:"name"`
	Service    string            `json:"service"`
	Kind       int               `json:"kind"`
	StartNano  int64             `json:"startTimeUnixNano"`
	EndNano    int64             `json:"endTimeUnixNano"`
	Attrs      map[string]string `json:"attributes,omitempty"`
	StatusCode int               `json:"statusCode"`
	StatusMsg  string            `json:"statusMessage,omitempty"`
	DurationMs float64           `json:"durationMs"`
}

// IsError reports an error-status span (OTLP status code 2).
func (s *Span) IsError() bool { return s.StatusCode == 2 }

func (s *Span) computeDuration() {
	if s.EndNano > s.StartNano {
		s.DurationMs = float64(s.EndNano-s.StartNano) / 1e6
	}
}

// Trace is all spans sharing a trace id.
type Trace struct {
	ID        string    `json:"traceId"`
	Spans     []*Span   `json:"spans"`
	FirstSeen time.Time `json:"firstSeen"`
}

// TraceSummary is the compact row for the trace list.
type TraceSummary struct {
	TraceID     string   `json:"traceId"`
	RootService string   `json:"rootService"`
	RootName    string   `json:"rootName"`
	StartNano   int64    `json:"startTimeUnixNano"`
	DurationMs  float64  `json:"durationMs"`
	SpanCount   int      `json:"spanCount"`
	ErrorCount  int      `json:"errorCount"`
	Services    []string `json:"services"`
	HasError    bool     `json:"hasError"`
}

// Store is a bounded, thread-safe trace store.
type Store struct {
	mu     sync.Mutex
	traces map[string]*Trace
	order  []string // trace ids, oldest first (eviction order)
	max    int
	now    func() time.Time
}

// NewStore caps retention at max traces (oldest evicted).
func NewStore(max int) *Store {
	if max <= 0 {
		max = 500
	}
	return &Store{traces: map[string]*Trace{}, max: max, now: time.Now}
}

// Add ingests spans, grouping them into their traces.
func (s *Store) Add(spans []*Span) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range spans {
		if sp.TraceID == "" || sp.SpanID == "" {
			continue
		}
		sp.computeDuration()
		t, ok := s.traces[sp.TraceID]
		if !ok {
			t = &Trace{ID: sp.TraceID, FirstSeen: s.now()}
			s.traces[sp.TraceID] = t
			s.order = append(s.order, sp.TraceID)
			// evict oldest beyond cap
			for len(s.order) > s.max {
				old := s.order[0]
				s.order = s.order[1:]
				delete(s.traces, old)
			}
		}
		t.Spans = append(t.Spans, sp)
	}
}

// Get returns a trace (defensive copy of the slice header).
func (s *Store) Get(id string) (*Trace, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.traces[id]
	if !ok {
		return nil, false
	}
	cp := &Trace{ID: t.ID, FirstSeen: t.FirstSeen, Spans: append([]*Span(nil), t.Spans...)}
	return cp, true
}

// Recent returns summaries newest first (by root start time).
func (s *Store) Recent(limit int) []TraceSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TraceSummary, 0, len(s.traces))
	for _, t := range s.traces {
		out = append(out, summarize(t))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartNano > out[j].StartNano })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// snapshot returns copies of all traces for the service-map computation.
func (s *Store) snapshot() []*Trace {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Trace, 0, len(s.traces))
	for _, t := range s.traces {
		out = append(out, &Trace{ID: t.ID, FirstSeen: t.FirstSeen, Spans: append([]*Span(nil), t.Spans...)})
	}
	return out
}

// rootSpan is the earliest span with no in-trace parent (empty parent, or a
// parent whose span is absent — a remote/continued trace).
func rootSpan(t *Trace) *Span {
	byID := make(map[string]bool, len(t.Spans))
	for _, sp := range t.Spans {
		byID[sp.SpanID] = true
	}
	var root *Span
	for _, sp := range t.Spans {
		if sp.ParentID == "" || !byID[sp.ParentID] {
			if root == nil || sp.StartNano < root.StartNano {
				root = sp
			}
		}
	}
	if root == nil && len(t.Spans) > 0 {
		root = t.Spans[0]
	}
	return root
}

func summarize(t *Trace) TraceSummary {
	sum := TraceSummary{TraceID: t.ID, SpanCount: len(t.Spans)}
	if len(t.Spans) == 0 {
		return sum
	}
	root := rootSpan(t)
	minStart, maxEnd := int64(1)<<62, int64(0)
	svcSet := map[string]bool{}
	for _, sp := range t.Spans {
		if sp.StartNano > 0 && sp.StartNano < minStart {
			minStart = sp.StartNano
		}
		if sp.EndNano > maxEnd {
			maxEnd = sp.EndNano
		}
		if sp.IsError() {
			sum.ErrorCount++
		}
		svcSet[sp.Service] = true
	}
	if root != nil {
		sum.RootService, sum.RootName, sum.StartNano = root.Service, root.Name, root.StartNano
	} else {
		sum.StartNano = minStart
	}
	if maxEnd > minStart {
		sum.DurationMs = float64(maxEnd-minStart) / 1e6
	}
	sum.HasError = sum.ErrorCount > 0
	svcs := make([]string, 0, len(svcSet))
	for s := range svcSet {
		svcs = append(svcs, s)
	}
	sort.Strings(svcs)
	sum.Services = svcs
	return sum
}
