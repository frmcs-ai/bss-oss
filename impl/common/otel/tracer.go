package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	crand "crypto/rand"
)

// SpanKind mirrors the OTLP SpanKind enum.
type SpanKind int

const (
	KindInternal SpanKind = 1
	KindServer   SpanKind = 2
	KindClient   SpanKind = 3
)

// StatusCode mirrors the OTLP status code enum.
type StatusCode int

const (
	StatusUnset StatusCode = 0
	StatusOK    StatusCode = 1
	StatusError StatusCode = 2
)

// Config configures a Tracer.
type Config struct {
	ServiceName string
	Endpoint    string  // OTLP/HTTP base; exporter POSTs {Endpoint}/v1/traces. "" disables export.
	SampleRatio float64 // 0..1 root sampling probability (default 1)
	Logger      *slog.Logger
}

// Tracer starts spans and owns the exporter.
type Tracer struct {
	service string
	ratio   float64
	exp     *exporter
	logger  *slog.Logger
}

// FromEnv builds a Tracer from OTEL_SERVICE_NAME, OTEL_EXPORTER_OTLP_ENDPOINT,
// and OTEL_TRACES_SAMPLER_ARG (0..1). Missing endpoint → export disabled but
// propagation still works (traceparent flows, spans are just not shipped).
func FromEnv(defaultService string, logger *slog.Logger) *Tracer {
	svc := os.Getenv("OTEL_SERVICE_NAME")
	if svc == "" {
		svc = defaultService
	}
	ratio := 1.0
	if a := os.Getenv("OTEL_TRACES_SAMPLER_ARG"); a != "" {
		if f, err := strconv.ParseFloat(a, 64); err == nil {
			ratio = f
		}
	}
	return New(Config{
		ServiceName: svc,
		Endpoint:    os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		SampleRatio: ratio,
		Logger:      logger,
	})
}

// New builds a Tracer.
func New(cfg Config) *Tracer {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = "unknown"
	}
	if cfg.SampleRatio <= 0 {
		cfg.SampleRatio = 1
	}
	if cfg.SampleRatio > 1 {
		cfg.SampleRatio = 1
	}
	t := &Tracer{service: cfg.ServiceName, ratio: cfg.SampleRatio, logger: cfg.Logger}
	if cfg.Endpoint != "" {
		t.exp = newExporter(cfg.Endpoint, cfg.ServiceName, cfg.Logger)
	}
	return t
}

// Service returns the tracer's service name.
func (t *Tracer) Service() string { return t.service }

// Span is one operation in a trace.
type Span struct {
	TraceID  string
	SpanID   string
	ParentID string
	Name     string
	Service  string
	Kind     SpanKind
	Sampled  bool
	start    time.Time
	end      time.Time
	attrs    map[string]string
	code     StatusCode
	msg      string
	tracer   *Tracer
	mu       sync.Mutex
	ended    bool
}

// StartRoot begins a trace, honouring an incoming remote parent (traceID +
// parentSpanID + sampled) when present — used by the server middleware.
func (t *Tracer) StartRoot(ctx context.Context, name string, kind SpanKind, remoteTrace, remoteParent string, remoteSampled, hasRemote bool) (context.Context, *Span) {
	s := &Span{Name: name, Service: t.service, Kind: kind, start: time.Now(), attrs: map[string]string{}, tracer: t}
	if hasRemote {
		s.TraceID, s.ParentID, s.Sampled = remoteTrace, remoteParent, remoteSampled
	} else {
		s.TraceID, s.Sampled = NewTraceID(), t.sampleDecision()
	}
	s.SpanID = NewSpanID()
	return ContextWithSpan(ctx, s), s
}

// Start begins a child span of the active span in ctx (or a new root if none).
func (t *Tracer) Start(ctx context.Context, name string, kind SpanKind) (context.Context, *Span) {
	parent := SpanFromContext(ctx)
	s := &Span{Name: name, Service: t.service, Kind: kind, SpanID: NewSpanID(), start: time.Now(), attrs: map[string]string{}, tracer: t}
	if parent != nil {
		s.TraceID, s.ParentID, s.Sampled = parent.TraceID, parent.SpanID, parent.Sampled
	} else {
		s.TraceID, s.Sampled = NewTraceID(), t.sampleDecision()
	}
	return ContextWithSpan(ctx, s), s
}

func (t *Tracer) sampleDecision() bool {
	if t.ratio >= 1 {
		return true
	}
	if t.ratio <= 0 {
		return false
	}
	n, err := crand.Int(crand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return true
	}
	return float64(n.Int64())/1_000_000 < t.ratio
}

// SetAttr adds a string attribute.
func (s *Span) SetAttr(k, v string) *Span {
	if s == nil {
		return s
	}
	s.mu.Lock()
	s.attrs[k] = v
	s.mu.Unlock()
	return s
}

// SetStatus records the span status (ok/error + message).
func (s *Span) SetStatus(code StatusCode, msg string) *Span {
	if s == nil {
		return s
	}
	s.mu.Lock()
	s.code, s.msg = code, msg
	s.mu.Unlock()
	return s
}

// Traceparent renders the W3C header for propagation to a downstream call.
func (s *Span) Traceparent() string {
	if s == nil {
		return ""
	}
	return FormatTraceparent(s.TraceID, s.SpanID, s.Sampled)
}

// End finalises the span and hands a sampled span to the exporter.
func (s *Span) End() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	s.end = time.Now()
	s.mu.Unlock()
	if s.Sampled && s.tracer != nil && s.tracer.exp != nil {
		s.tracer.exp.enqueue(s)
	}
}

// Shutdown flushes the exporter.
func (t *Tracer) Shutdown(ctx context.Context) {
	if t.exp != nil {
		t.exp.shutdown(ctx)
	}
}

// ── OTLP/HTTP (JSON) exporter ──

type exporter struct {
	url     string
	service string
	cli     *http.Client
	ch      chan *Span
	logger  *slog.Logger
	wg      sync.WaitGroup
}

func newExporter(endpoint, service string, logger *slog.Logger) *exporter {
	e := &exporter{
		url:     trimSlash(endpoint) + "/v1/traces",
		service: service,
		cli:     &http.Client{Timeout: 4 * time.Second},
		ch:      make(chan *Span, 2048),
		logger:  logger,
	}
	e.wg.Add(1)
	go e.run()
	return e
}

func (e *exporter) enqueue(s *Span) {
	select {
	case e.ch <- s:
	default: // full — drop, never block the request path
	}
}

func (e *exporter) run() {
	defer e.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	batch := make([]*Span, 0, 128)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		e.post(batch)
		batch = batch[:0]
	}
	for {
		select {
		case s, ok := <-e.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, s)
			if len(batch) >= 128 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (e *exporter) shutdown(ctx context.Context) {
	close(e.ch)
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (e *exporter) post(spans []*Span) {
	body, err := json.Marshal(buildOTLP(e.service, spans))
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, e.url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.cli.Do(req)
	if err != nil {
		e.logger.Debug("otlp export failed", "err", err)
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

// ── OTLP/HTTP JSON shapes (subset). trace_id/span_id are hex strings, the
// widely-interoperable OTLP/JSON convention; 64-bit times are string-encoded. ──

type otlpPayload struct {
	ResourceSpans []otlpResourceSpans `json:"resourceSpans"`
}
type otlpResourceSpans struct {
	Resource   otlpResource     `json:"resource"`
	ScopeSpans []otlpScopeSpans `json:"scopeSpans"`
}
type otlpResource struct {
	Attributes []otlpKV `json:"attributes"`
}
type otlpScopeSpans struct {
	Scope otlpScope  `json:"scope"`
	Spans []otlpSpan `json:"spans"`
}
type otlpScope struct {
	Name string `json:"name"`
}
type otlpSpan struct {
	TraceID           string     `json:"traceId"`
	SpanID            string     `json:"spanId"`
	ParentSpanID      string     `json:"parentSpanId,omitempty"`
	Name              string     `json:"name"`
	Kind              int        `json:"kind"`
	StartTimeUnixNano string     `json:"startTimeUnixNano"`
	EndTimeUnixNano   string     `json:"endTimeUnixNano"`
	Attributes        []otlpKV   `json:"attributes,omitempty"`
	Status            otlpStatus `json:"status"`
}
type otlpStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}
type otlpKV struct {
	Key   string     `json:"key"`
	Value otlpAnyVal `json:"value"`
}
type otlpAnyVal struct {
	StringValue string `json:"stringValue"`
}

func buildOTLP(service string, spans []*Span) otlpPayload {
	out := make([]otlpSpan, 0, len(spans))
	for _, s := range spans {
		s.mu.Lock()
		attrs := make([]otlpKV, 0, len(s.attrs))
		for k, v := range s.attrs {
			attrs = append(attrs, otlpKV{Key: k, Value: otlpAnyVal{StringValue: v}})
		}
		out = append(out, otlpSpan{
			TraceID:           s.TraceID,
			SpanID:            s.SpanID,
			ParentSpanID:      s.ParentID,
			Name:              s.Name,
			Kind:              int(s.Kind),
			StartTimeUnixNano: strconv.FormatInt(s.start.UnixNano(), 10),
			EndTimeUnixNano:   strconv.FormatInt(s.end.UnixNano(), 10),
			Attributes:        attrs,
			Status:            otlpStatus{Code: int(s.code), Message: s.msg},
		})
		s.mu.Unlock()
	}
	return otlpPayload{ResourceSpans: []otlpResourceSpans{{
		Resource:   otlpResource{Attributes: []otlpKV{{Key: "service.name", Value: otlpAnyVal{StringValue: service}}}},
		ScopeSpans: []otlpScopeSpans{{Scope: otlpScope{Name: "mmt-studio/otel"}, Spans: out}},
	}}}
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
