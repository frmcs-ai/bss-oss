// Package core is the AI model lifecycle manager — TMF915 northbound
// shape over a TS 28.105-flavoured state machine, with the governance
// gate made structural: no model reaches "serving" without its IG1251
// canvas ref and validation metrics, and demotion is a first-class
// transition (consumers fall back to rule-based — Manage 2.2).
package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Lifecycle states (TS 28.105 aiMlModel flavour).
var transitions = map[string][]string{
	"registered": {"training"},
	"training":   {"validated", "failed"},
	"validated":  {"serving", "failed"},
	"serving":    {"demoted"},
	"demoted":    {"training"}, // retrain path
}

// Model is one managed AI/ML model.
type Model struct {
	ID        string             `json:"id"`
	Href      string             `json:"href,omitempty"`
	Name      string             `json:"name"`
	Purpose   string             `json:"purpose"` // e.g. intent-degradation-prediction
	State     string             `json:"lifecycleState"`
	CanvasRef string             `json:"aiCanvasRef,omitempty"` // IG1251 canvas (governance)
	Metrics   map[string]float64 `json:"validationMetrics,omitempty"`
	Endpoint  string             `json:"inferenceEndpoint,omitempty"`
	Reason    string             `json:"stateReason,omitempty"`
	Created   time.Time          `json:"created"`
	Updated   time.Time          `json:"lastUpdate"`
}

// Config for the server.
type Config struct {
	BasePath string
	Logger   *slog.Logger
}

// Server manages the registry.
type Server struct {
	cfg     Config
	emitter *events.Emitter
	logger  *slog.Logger

	mu     sync.RWMutex
	models map[string]*Model
}

// NewServer wires the registry.
func NewServer(cfg Config, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/aiManagement/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, emitter: emitter, logger: logger, models: map[string]*Model{}}
}

type tmfError struct {
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty"`
}

// Router builds the chi router.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Post("/aiModel", s.register)
		r.Get("/aiModel", s.list)
		r.Get("/aiModel/{id}", s.get)
		r.Patch("/aiModel/{id}", s.transition)
	})
	return r
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in Model
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.Purpose == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "name and purpose required"})
		return
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	m := &Model{ID: "model-" + hex.EncodeToString(b), Name: in.Name, Purpose: in.Purpose,
		CanvasRef: in.CanvasRef, State: "registered"}
	now := time.Now().UTC()
	m.Created, m.Updated = now, now
	s.mu.Lock()
	s.models[m.ID] = m
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "AiModelCreateEvent", s.view(m))
	writeJSON(w, http.StatusCreated, s.view(m))
}

type patchBody struct {
	State     string             `json:"lifecycleState"`
	CanvasRef string             `json:"aiCanvasRef,omitempty"`
	Metrics   map[string]float64 `json:"validationMetrics,omitempty"`
	Endpoint  string             `json:"inferenceEndpoint,omitempty"`
	Reason    string             `json:"stateReason,omitempty"`
}

// transition drives the lifecycle; the serving gate is the governance
// rule: canvas + metrics or no serving, full stop.
func (s *Server) transition(w http.ResponseWriter, r *http.Request) {
	var in patchBody
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.State == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "lifecycleState required"})
		return
	}
	id := chi.URLParam(r, "id")
	s.mu.Lock()
	m, ok := s.models[id]
	if !ok {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "aiModel not found"})
		return
	}
	legal := false
	for _, to := range transitions[m.State] {
		if to == in.State {
			legal = true
		}
	}
	if !legal {
		from := m.State
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "illegal transition " + from + " → " + in.State})
		return
	}
	if in.CanvasRef != "" {
		m.CanvasRef = in.CanvasRef
	}
	if in.Metrics != nil {
		m.Metrics = in.Metrics
	}
	if in.State == "serving" {
		if m.CanvasRef == "" || len(m.Metrics) == 0 {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, tmfError{Code: "409",
				Reason:  "governance gate: serving requires aiCanvasRef (IG1251) and validationMetrics (NIST AI RMF Measure)",
				Message: "no model serves without its canvas row and measured quality"})
			return
		}
		if in.Endpoint == "" {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "serving requires inferenceEndpoint"})
			return
		}
		m.Endpoint = in.Endpoint
	}
	if in.State == "demoted" {
		m.Endpoint = "" // consumers fall back to rule-based (Manage 2.2)
		if in.Reason == "" {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "demotion requires a stateReason (e.g. drift)"})
			return
		}
	}
	m.State = in.State
	m.Reason = in.Reason
	m.Updated = time.Now().UTC()
	cp := s.view(m)
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "AiModelStateChangeEvent", cp)
	if in.State == "demoted" {
		s.logger.Warn("model demoted — consumers fall back to rule-based", "model", id, "reason", in.Reason)
	}
	writeJSON(w, http.StatusOK, cp)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("lifecycleState")
	s.mu.RLock()
	out := []*Model{}
	for _, m := range s.models {
		if state != "" && m.State != state {
			continue
		}
		out = append(out, s.view(m))
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	m, ok := s.models[chi.URLParam(r, "id")]
	var out *Model
	if ok {
		out = s.view(m)
	}
	s.mu.RUnlock()
	if out == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "aiModel not found"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) view(m *Model) *Model {
	c := *m
	c.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/aiModel/" + m.ID
	return &c
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
