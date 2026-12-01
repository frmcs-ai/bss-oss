package obs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// a three-span provisioning trace: portal → gateway → mns, gateway also
// calls UDR (the slow hop), mns errors.
const sampleOTLP = `{"resourceSpans":[
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"provisioning-gateway"}}]},
  "scopeSpans":[{"spans":[
    {"traceId":"1111111111111111111111111111aaaa","spanId":"aaaa000000000001","name":"POST /provision","kind":2,"startTimeUnixNano":"1000000000","endTimeUnixNano":"1100000000","status":{"code":1}},
    {"traceId":"1111111111111111111111111111aaaa","spanId":"aaaa000000000002","parentSpanId":"aaaa000000000001","name":"PUT udr","kind":3,"startTimeUnixNano":"1005000000","endTimeUnixNano":"1080000000","attributes":[{"key":"net.peer.name","value":{"stringValue":"udr"}}],"status":{"code":1}}
  ]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"mns-northbound"}}]},
  "scopeSpans":[{"spans":[
    {"traceId":"1111111111111111111111111111aaaa","spanId":"bbbb000000000001","parentSpanId":"aaaa000000000001","name":"PUT ProvMnS","kind":2,"startTimeUnixNano":"1010000000","endTimeUnixNano":"1030000000","status":{"code":2,"message":"UDR 502"}}
  ]}]}
]}`

func ingest(t *testing.T, s *Server, body string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("ingest status %d: %s", w.Code, w.Body.String())
	}
}

func TestIngestAndList(t *testing.T) {
	s := NewServer(NewStore(10), nil)
	ingest(t, s, sampleOTLP)

	r := httptest.NewRequest(http.MethodGet, "/api/obs/traces", nil)
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	var got struct{ Traces []TraceSummary }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Traces) != 1 {
		t.Fatalf("want 1 trace, got %d", len(got.Traces))
	}
	sm := got.Traces[0]
	if sm.SpanCount != 3 || sm.RootService != "provisioning-gateway" || !sm.HasError {
		t.Fatalf("bad summary: %+v", sm)
	}
	if len(sm.Services) != 2 {
		t.Fatalf("want 2 services, got %v", sm.Services)
	}
}

func TestAnalyzeFindsError(t *testing.T) {
	s := NewServer(NewStore(10), nil)
	ingest(t, s, sampleOTLP)

	r := httptest.NewRequest(http.MethodGet, "/api/obs/analyze/1111111111111111111111111111aaaa", nil)
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	var a Analysis
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.ErrorCount != 1 || len(a.Errors) == 0 {
		t.Fatalf("expected 1 error span, got %+v", a)
	}
	if a.Errors[0].Service != "mns-northbound" || !strings.Contains(a.Errors[0].StatusMsg, "502") {
		t.Fatalf("wrong error span: %+v", a.Errors[0])
	}
	if !strings.Contains(a.Summary, "mns-northbound") {
		t.Fatalf("summary should name the failing service: %q", a.Summary)
	}
	// critical path starts at the root
	if len(a.CriticalPath) == 0 || a.CriticalPath[0].Service != "provisioning-gateway" {
		t.Fatalf("critical path should start at root: %+v", a.CriticalPath)
	}
}

func TestServiceMapEdges(t *testing.T) {
	s := NewServer(NewStore(10), nil)
	ingest(t, s, sampleOTLP)

	r := httptest.NewRequest(http.MethodGet, "/api/obs/services", nil)
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	var sm ServiceMap
	if err := json.Unmarshal(w.Body.Bytes(), &sm); err != nil {
		t.Fatal(err)
	}
	if len(sm.Services) != 2 {
		t.Fatalf("want 2 services, got %+v", sm.Services)
	}
	// edge provisioning-gateway -> mns-northbound (the cross-service parent link)
	var found bool
	for _, e := range sm.Edges {
		if e.From == "provisioning-gateway" && e.To == "mns-northbound" {
			found = true
			if e.Errors != 1 {
				t.Errorf("edge should carry the error: %+v", e)
			}
		}
	}
	if !found {
		t.Fatalf("missing gateway→mns edge: %+v", sm.Edges)
	}
}
