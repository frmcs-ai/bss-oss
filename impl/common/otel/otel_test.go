package otel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestTraceparentRoundTrip(t *testing.T) {
	tid, sid := NewTraceID(), NewSpanID()
	tp := FormatTraceparent(tid, sid, true)
	gt, gs, sampled, ok := ParseTraceparent(tp)
	if !ok || gt != tid || gs != sid || !sampled {
		t.Fatalf("round-trip failed: %s -> %q %q %v %v", tp, gt, gs, sampled, ok)
	}
	if len(tid) != 32 || len(sid) != 16 {
		t.Fatalf("id lengths wrong: %d %d", len(tid), len(sid))
	}
}

func TestParseTraceparentRejectsBad(t *testing.T) {
	bad := []string{
		"", "garbage", "00-tooShort-x-01",
		"01-" + repeat("a", 32) + "-" + repeat("b", 16) + "-01", // wrong version (must be 00)
		"00-" + repeat("0", 32) + "-" + repeat("b", 16) + "-01", // all-zero trace id
		"00-" + repeat("z", 32) + "-" + repeat("b", 16) + "-01", // non-hex trace id
	}
	for _, h := range bad {
		if _, _, _, ok := ParseTraceparent(h); ok {
			t.Errorf("expected reject for %q", h)
		}
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}

func TestEndToEndExport(t *testing.T) {
	var (
		mu       sync.Mutex
		received otlpPayload
		got      = make(chan struct{}, 1)
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/traces" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		_ = json.Unmarshal(body, &received)
		mu.Unlock()
		select {
		case got <- struct{}{}:
		default:
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	tr := New(Config{ServiceName: "svc-a", Endpoint: srv.URL, SampleRatio: 1})

	// Simulate an inbound request continuing a remote trace via the middleware.
	remoteTID := NewTraceID()
	remoteParent := NewSpanID()
	var serverSpanID string
	h := tr.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverSpanID = SpanFromContext(r.Context()).SpanID
		// a child client span within the handler
		_, cs := tr.Start(r.Context(), "call downstream", KindClient)
		cs.SetAttr("peer", "svc-b")
		cs.End()
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest(http.MethodGet, "/provision", nil)
	req.Header.Set("traceparent", FormatTraceparent(remoteTID, remoteParent, true))
	h.ServeHTTP(httptest.NewRecorder(), req)

	tr.Shutdown(context.Background())

	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Fatal("exporter never posted")
	}

	mu.Lock()
	defer mu.Unlock()
	spans := collectSpans(received)
	if len(spans) < 2 {
		t.Fatalf("want >=2 spans, got %d", len(spans))
	}
	// server span continues the remote trace + parents to the remote span
	var server, client *otlpSpan
	for i := range spans {
		switch spans[i].Kind {
		case int(KindServer):
			server = &spans[i]
		case int(KindClient):
			client = &spans[i]
		}
	}
	if server == nil || client == nil {
		t.Fatalf("missing server/client span: %+v", spans)
	}
	if server.TraceID != remoteTID {
		t.Errorf("server span should continue remote trace: got %s want %s", server.TraceID, remoteTID)
	}
	if server.ParentSpanID != remoteParent {
		t.Errorf("server span parent = %s want %s", server.ParentSpanID, remoteParent)
	}
	if client.TraceID != remoteTID || client.ParentSpanID != serverSpanID {
		t.Errorf("client span should be child of server span in same trace: %+v", client)
	}
}

func collectSpans(p otlpPayload) []otlpSpan {
	var out []otlpSpan
	for _, rs := range p.ResourceSpans {
		for _, ss := range rs.ScopeSpans {
			out = append(out, ss.Spans...)
		}
	}
	return out
}
