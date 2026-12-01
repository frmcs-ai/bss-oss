// server.go — obs-ai's HTTP surface: the OTLP/HTTP trace-ingest endpoint plus
// the query API the portal Observability page and the AI RCA copilot read.
//
//	POST /v1/traces                OTLP/HTTP (JSON) trace ingest
//	GET  /api/obs/traces[?limit=]  recent trace summaries (newest first)
//	GET  /api/obs/traces/{id}      one trace's spans (the waterfall)
//	GET  /api/obs/analyze/{id}     deterministic RCA grounding for a trace
//	GET  /api/obs/services         service map: RED per service + call edges
//	GET  /healthz | /readyz
package obs

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
)

// Server holds the store.
type Server struct {
	store *Store
	log   *slog.Logger
}

// NewServer builds the obs-ai server over a bounded store.
func NewServer(store *Store, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{store: store, log: logger}
}

// Routes returns the HTTP handler.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("POST /v1/traces", s.ingest)
	mux.HandleFunc("GET /api/obs/traces", s.listTraces)
	mux.HandleFunc("GET /api/obs/traces/{id}", s.getTrace)
	mux.HandleFunc("GET /api/obs/analyze/{id}", s.analyze)
	mux.HandleFunc("GET /api/obs/services", s.services)
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	var p otlpTraces
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	if err := dec.Decode(&p); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad OTLP body: " + err.Error()})
		return
	}
	spans := flatten(p)
	s.store.Add(spans)
	s.log.Debug("otlp ingest", "spans", len(spans))
	// OTLP/HTTP success is an empty 200 (partial success object omitted).
	writeJSON(w, 200, map[string]any{})
}

func (s *Server) listTraces(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	writeJSON(w, 200, map[string]any{"traces": s.store.Recent(limit)})
}

func (s *Server) getTrace(w http.ResponseWriter, r *http.Request) {
	t, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "trace not found"})
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) analyze(w http.ResponseWriter, r *http.Request) {
	t, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "trace not found"})
		return
	}
	writeJSON(w, 200, Analyze(t))
}

func (s *Server) services(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, BuildServiceMap(s.store.snapshot()))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
