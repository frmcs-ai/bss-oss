package otel

import (
	"context"
	"net/http"
	"strconv"
)

// Middleware wraps an http.Handler: it continues an incoming W3C trace (or
// starts a fresh one), opens a SERVER span for the request, and records the
// method, target, and response status. Zero-config — drop it in front of any
// ServeMux/chi router.
func (t *Tracer) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid, pid, sampled, ok := ParseTraceparent(r.Header.Get("traceparent"))
		ctx, span := t.StartRoot(r.Context(), r.Method+" "+r.URL.Path, KindServer, tid, pid, sampled, ok)
		span.SetAttr("http.method", r.Method)
		span.SetAttr("http.target", r.URL.Path)
		span.SetAttr("http.route", r.URL.Path)

		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r.WithContext(ctx))

		span.SetAttr("http.status_code", strconv.Itoa(sw.status))
		if sw.status >= 500 {
			span.SetStatus(StatusError, http.StatusText(sw.status))
		} else {
			span.SetStatus(StatusOK, "")
		}
		span.End()
	})
}

type statusWriter struct {
	http.ResponseWriter
	status  int
	written bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.written {
		w.status = code
		w.written = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(b)
}

// Flush satisfies http.Flusher when the wrapped writer supports it (SSE).
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Inject writes the active span's traceparent into an outbound header set.
func Inject(ctx context.Context, h http.Header) {
	if s := SpanFromContext(ctx); s != nil {
		h.Set("traceparent", s.Traceparent())
	}
}

// RoundTripper wraps a transport so every outbound request opens a CLIENT
// child span and propagates traceparent downstream. Attach it to an
// http.Client used for service-to-service calls.
func (t *Tracer) RoundTripper(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &roundTripper{base: base, tracer: t}
}

type roundTripper struct {
	base   http.RoundTripper
	tracer *Tracer
}

func (rt *roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, span := rt.tracer.Start(req.Context(), req.Method+" "+req.URL.Host, KindClient)
	span.SetAttr("http.method", req.Method)
	span.SetAttr("http.url", req.URL.String())
	span.SetAttr("net.peer.name", req.URL.Host)

	req = req.Clone(ctx)
	req.Header.Set("traceparent", span.Traceparent())

	resp, err := rt.base.RoundTrip(req)
	if err != nil {
		span.SetStatus(StatusError, err.Error())
		span.End()
		return resp, err
	}
	span.SetAttr("http.status_code", strconv.Itoa(resp.StatusCode))
	if resp.StatusCode >= 500 {
		span.SetStatus(StatusError, http.StatusText(resp.StatusCode))
	} else {
		span.SetStatus(StatusOK, "")
	}
	span.End()
	return resp, nil
}
