// Package otel is the estate's dependency-light OpenTelemetry tracing layer:
// real W3C Trace Context propagation over the existing net/http services plus
// an OTLP/HTTP (JSON) exporter — SDK-free, matching the impl/common zero-dep
// idiom, yet wire-compatible with a real OTel Collector / Tempo so the lean
// obs-ai backend can later be swapped for the full stack without touching the
// instrumented services.
//
// This file is the propagation core: W3C `traceparent` parse/format, ID
// generation, and the context carrier for the active span.
package otel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// W3C trace-context version-00 traceparent: "00-<32hex trace>-<16hex span>-<2hex flags>".
const (
	flagSampled = 0x01
	tpVersion   = "00"
)

// NewTraceID returns a random 16-byte (32-hex) trace id.
func NewTraceID() string { return randHex(16) }

// NewSpanID returns a random 8-byte (16-hex) span id.
func NewSpanID() string { return randHex(8) }

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand should not fail; a zero id is still valid-shaped.
		return strings.Repeat("0", n*2)
	}
	return hex.EncodeToString(b)
}

// ParseTraceparent extracts the trace id, parent span id, and sampled flag
// from a W3C traceparent header. ok is false when the header is missing or
// malformed (the caller then starts a fresh root trace).
func ParseTraceparent(h string) (traceID, spanID string, sampled, ok bool) {
	parts := strings.Split(strings.TrimSpace(h), "-")
	if len(parts) != 4 {
		return "", "", false, false
	}
	ver, tid, sid, flags := parts[0], parts[1], parts[2], parts[3]
	if ver != tpVersion || len(tid) != 32 || len(sid) != 16 || len(flags) != 2 {
		return "", "", false, false
	}
	if !isHex(tid) || !isHex(sid) || !isHex(flags) || isAllZero(tid) || isAllZero(sid) {
		return "", "", false, false
	}
	fb, err := hex.DecodeString(flags)
	if err != nil {
		return "", "", false, false
	}
	return tid, sid, fb[0]&flagSampled != 0, true
}

// FormatTraceparent renders a W3C traceparent header for a span.
func FormatTraceparent(traceID, spanID string, sampled bool) string {
	flags := "00"
	if sampled {
		flags = "01"
	}
	return tpVersion + "-" + traceID + "-" + spanID + "-" + flags
}

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func isAllZero(s string) bool {
	for _, c := range s {
		if c != '0' {
			return false
		}
	}
	return true
}

// ── context carrier ──

type ctxKey struct{}

// ContextWithSpan returns a context carrying span as the active span.
func ContextWithSpan(ctx context.Context, s *Span) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// SpanFromContext returns the active span, or nil.
func SpanFromContext(ctx context.Context) *Span {
	if s, ok := ctx.Value(ctxKey{}).(*Span); ok {
		return s
	}
	return nil
}
