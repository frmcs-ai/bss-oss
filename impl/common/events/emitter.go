// Package events is the gateway's TMF688 producer: every state change
// fans out on the studio's single event spine, best-effort with a
// bounded budget — the spine being down must never block provisioning
// (backpressure belongs to the spine, not its producers).
package events

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/otel"
)

// Event is the TMF688 envelope subset the gateway produces.
type Event struct {
	EventID   string      `json:"eventId"`
	EventTime time.Time   `json:"eventTime"`
	EventType string      `json:"eventType"`
	Source    string      `json:"source"`
	Event     interface{} `json:"event"`
}

// Emitter posts TMF688 events. A zero URL disables emission (isolated
// dev) — Emit becomes a logged no-op.
type Emitter struct {
	url    string
	source string
	cli    *http.Client
	logger *slog.Logger
}

// New builds an emitter. source names the producing component on every
// event; timeout bounds each POST.
func New(url, source string, timeout time.Duration, logger *slog.Logger) *Emitter {
	if logger == nil {
		logger = slog.Default()
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if source == "" {
		source = "unknown"
	}
	return &Emitter{url: url, source: source, cli: &http.Client{Timeout: timeout}, logger: logger}
}

// WithTracer instruments outbound event POSTs: the client's transport is
// wrapped so each emission opens an OpenTelemetry CLIENT span and propagates
// W3C traceparent to the TMF688 spine — turning event fan-out into a visible
// hop in the trace. No-op when tracer is nil. Emit already builds requests
// with the caller's context, so the span parents correctly with zero further
// changes at call sites.
func (e *Emitter) WithTracer(t *otel.Tracer) *Emitter {
	if t != nil {
		e.cli.Transport = t.RoundTripper(e.cli.Transport)
	}
	return e
}

// Emit posts one event. Failures are logged, never returned — callers
// must not couple provisioning outcomes to spine availability.
func (e *Emitter) Emit(ctx context.Context, eventType string, payload interface{}) {
	if e.url == "" {
		e.logger.Debug("tmf688 emission disabled", "eventType", eventType)
		return
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	body, err := json.Marshal(Event{
		EventID:   "ev-" + hex.EncodeToString(id),
		EventTime: time.Now().UTC(),
		EventType: eventType,
		Source:    e.source,
		Event:     payload,
	})
	if err != nil {
		e.logger.Error("tmf688 marshal failed", "eventType", eventType, "err", err)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url+"/event", bytes.NewReader(body))
	if err != nil {
		e.logger.Error("tmf688 request build failed", "err", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.cli.Do(req)
	if err != nil {
		e.logger.Warn("tmf688 emit failed", "eventType", eventType, "err", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		e.logger.Warn("tmf688 emit rejected", "eventType", eventType, "status", resp.StatusCode)
	}
}
