// analyze.go — deterministic trace analysis. Before any LLM is involved, this
// extracts the facts an operator (or the RCA copilot) needs: the critical
// (hot) path through the trace, the span with the most self-time, and the
// error spans. These findings are both directly renderable in the UI and the
// grounding handed to the AI RCA copilot, so the AI narrates real evidence
// rather than hallucinating. A parallel service map gives RED (rate/errors/
// duration) per service plus the call edges between them.
package obs

import "sort"

// SpanRef is a compact pointer to a span in a finding.
type SpanRef struct {
	SpanID     string  `json:"spanId"`
	Service    string  `json:"service"`
	Name       string  `json:"name"`
	DurationMs float64 `json:"durationMs"`
	SelfMs     float64 `json:"selfMs"`
	StatusMsg  string  `json:"statusMessage,omitempty"`
	Error      bool    `json:"error"`
}

// Analysis is the deterministic root-cause grounding for one trace.
type Analysis struct {
	TraceID      string    `json:"traceId"`
	RootService  string    `json:"rootService"`
	RootName     string    `json:"rootName"`
	DurationMs   float64   `json:"durationMs"`
	SpanCount    int       `json:"spanCount"`
	Services     []string  `json:"services"`
	ErrorCount   int       `json:"errorCount"`
	CriticalPath []SpanRef `json:"criticalPath"`
	Slowest      *SpanRef  `json:"slowest,omitempty"`
	Errors       []SpanRef `json:"errors,omitempty"`
	Summary      string    `json:"summary"`
}

func selfMs(sp *Span, children map[string][]*Span) float64 {
	self := sp.DurationMs
	for _, c := range children[sp.SpanID] {
		self -= c.DurationMs
	}
	if self < 0 {
		self = 0
	}
	return self
}

func ref(sp *Span, children map[string][]*Span) SpanRef {
	return SpanRef{
		SpanID:     sp.SpanID,
		Service:    sp.Service,
		Name:       sp.Name,
		DurationMs: round2(sp.DurationMs),
		SelfMs:     round2(selfMs(sp, children)),
		StatusMsg:  sp.StatusMsg,
		Error:      sp.IsError(),
	}
}

// Analyze produces the deterministic root-cause grounding for a trace.
func Analyze(t *Trace) Analysis {
	sum := summarize(t)
	a := Analysis{
		TraceID:     t.ID,
		RootService: sum.RootService,
		RootName:    sum.RootName,
		DurationMs:  round2(sum.DurationMs),
		SpanCount:   sum.SpanCount,
		Services:    sum.Services,
		ErrorCount:  sum.ErrorCount,
	}
	if len(t.Spans) == 0 {
		a.Summary = "empty trace"
		return a
	}
	children := map[string][]*Span{}
	byID := map[string]*Span{}
	for _, sp := range t.Spans {
		byID[sp.SpanID] = sp
		children[sp.ParentID] = append(children[sp.ParentID], sp)
	}
	// Critical (hot) path: from the root, descend into the longest child.
	root := rootSpan(t)
	for cur := root; cur != nil; {
		a.CriticalPath = append(a.CriticalPath, ref(cur, children))
		kids := children[cur.SpanID]
		if len(kids) == 0 {
			break
		}
		var next *Span
		for _, k := range kids {
			if next == nil || k.DurationMs > next.DurationMs {
				next = k
			}
		}
		cur = next
	}
	// Slowest by self-time.
	var slow *Span
	var slowSelf float64
	for _, sp := range t.Spans {
		if sm := selfMs(sp, children); slow == nil || sm > slowSelf {
			slow, slowSelf = sp, sm
		}
	}
	if slow != nil {
		r := ref(slow, children)
		a.Slowest = &r
	}
	// Errors, deepest/most-specific first (leaf errors are usually the cause).
	for _, sp := range t.Spans {
		if sp.IsError() {
			a.Errors = append(a.Errors, ref(sp, children))
		}
	}
	sort.Slice(a.Errors, func(i, j int) bool { return a.Errors[i].DurationMs < a.Errors[j].DurationMs })
	a.Summary = deterministicSummary(a)
	return a
}

func deterministicSummary(a Analysis) string {
	switch {
	case a.ErrorCount > 0 && len(a.Errors) > 0:
		e := a.Errors[0]
		msg := e.StatusMsg
		if msg == "" {
			msg = "error status"
		}
		return "Trace failed: " + e.Service + " span \"" + e.Name + "\" reported \"" + msg + "\"."
	case a.Slowest != nil && a.DurationMs > 0:
		pct := 0.0
		if a.DurationMs > 0 {
			pct = 100 * a.Slowest.SelfMs / a.DurationMs
		}
		return a.Slowest.Service + " span \"" + a.Slowest.Name + "\" dominates: " +
			ftoa(round2(a.Slowest.SelfMs)) + "ms self-time (" + ftoa(round1(pct)) + "% of " + ftoa(a.DurationMs) + "ms)."
	default:
		return "Trace completed in " + ftoa(a.DurationMs) + "ms across " + itoa(a.SpanCount) + " spans."
	}
}

// ── service map (RED + edges) ──

// ServiceStat is per-service rate/errors/duration.
type ServiceStat struct {
	Service   string  `json:"service"`
	Spans     int     `json:"spans"`
	Errors    int     `json:"errors"`
	AvgMs     float64 `json:"avgMs"`
	P95Ms     float64 `json:"p95Ms"`
	ErrorRate float64 `json:"errorRate"`
}

// Edge is a call dependency parent.Service → child.Service.
type Edge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Calls  int    `json:"calls"`
	Errors int    `json:"errors"`
}

// ServiceMap is the fleet-wide RED + dependency graph.
type ServiceMap struct {
	Services []ServiceStat `json:"services"`
	Edges    []Edge        `json:"edges"`
	Traces   int           `json:"traces"`
}

// BuildServiceMap folds all retained traces into a service map.
func BuildServiceMap(traces []*Trace) ServiceMap {
	durs := map[string][]float64{}
	errs := map[string]int{}
	edges := map[string]*Edge{}
	for _, t := range traces {
		byID := map[string]*Span{}
		for _, sp := range t.Spans {
			byID[sp.SpanID] = sp
		}
		for _, sp := range t.Spans {
			durs[sp.Service] = append(durs[sp.Service], sp.DurationMs)
			if sp.IsError() {
				errs[sp.Service]++
			}
			if p, ok := byID[sp.ParentID]; ok && p.Service != sp.Service {
				key := p.Service + "\x00" + sp.Service
				e := edges[key]
				if e == nil {
					e = &Edge{From: p.Service, To: sp.Service}
					edges[key] = e
				}
				e.Calls++
				if sp.IsError() {
					e.Errors++
				}
			}
		}
	}
	stats := make([]ServiceStat, 0, len(durs))
	for svc, ds := range durs {
		st := ServiceStat{Service: svc, Spans: len(ds), Errors: errs[svc]}
		st.AvgMs = round2(mean(ds))
		st.P95Ms = round2(percentile(ds, 95))
		if st.Spans > 0 {
			st.ErrorRate = round2(100 * float64(st.Errors) / float64(st.Spans))
		}
		stats = append(stats, st)
	}
	sort.Slice(stats, func(i, j int) bool { return stats[i].Service < stats[j].Service })
	edgeList := make([]Edge, 0, len(edges))
	for _, e := range edges {
		edgeList = append(edgeList, *e)
	}
	sort.Slice(edgeList, func(i, j int) bool {
		if edgeList[i].From != edgeList[j].From {
			return edgeList[i].From < edgeList[j].From
		}
		return edgeList[i].To < edgeList[j].To
	})
	return ServiceMap{Services: stats, Edges: edgeList, Traces: len(traces)}
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	cp := append([]float64(nil), xs...)
	sort.Float64s(cp)
	idx := int(p / 100 * float64(len(cp)-1))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}
