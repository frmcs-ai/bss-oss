// Package north is the TMF724 incident manager: the escalation target
// of every loop in the studio. Incidents are raised by machines
// (closed-loop-runtime, intent-oss escalations) and worked by humans
// (NOC via portal) — ack/resolve/close with TMF688 events throughout.
package north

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

// States per TMF724 (subset).
var transitions = map[string][]string{
	"raised":       {"acknowledged", "resolved"},
	"acknowledged": {"inProgress", "resolved"},
	"inProgress":   {"resolved"},
	"resolved":     {"closed"},
}

var severities = map[string]bool{"critical": true, "major": true, "minor": true, "warning": true}

// Incident is one record.
type Incident struct {
	ID         string          `json:"id"`
	Href       string          `json:"href,omitempty"`
	State      string          `json:"state"`
	Severity   string          `json:"severity"`
	Category   string          `json:"category,omitempty"` // alarm | drift | intent-escalation | manual
	Name       string          `json:"name"`
	SourceRef  string          `json:"sourceRef,omitempty"` // alarmId / intentId / rf id
	Evidence   json.RawMessage `json:"evidence,omitempty"`  // the triggering event, verbatim
	Resolution string          `json:"resolution,omitempty"`
	Created    time.Time       `json:"creationDate"`
	Updated    time.Time       `json:"lastUpdate"`
}

// Config for the server.
type Config struct {
	BasePath string
	Logger   *slog.Logger
}

// Server manages incidents.
type Server struct {
	cfg     Config
	emitter *events.Emitter
	logger  *slog.Logger

	mu        sync.RWMutex
	incidents map[string]*Incident
	bySource  map[string]string // sourceRef → open incident id (dedup)
}

// NewServer wires the manager.
func NewServer(cfg Config, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/incidentManagement/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, emitter: emitter, logger: logger,
		incidents: map[string]*Incident{}, bySource: map[string]string{}}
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
		r.Post("/incident", s.create)
		r.Get("/incident", s.list)
		r.Get("/incident/{id}", s.get)
		r.Patch("/incident/{id}", s.patch)
	})
	return r
}

type incidentCreate struct {
	Severity  string          `json:"severity"`
	Category  string          `json:"category,omitempty"`
	Name      string          `json:"name"`
	SourceRef string          `json:"sourceRef,omitempty"`
	Evidence  json.RawMessage `json:"evidence,omitempty"`
}

// create raises an incident; an open incident with the same sourceRef
// is returned instead of duplicated (loops re-fire, tickets don't).
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var in incidentCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "name required"})
		return
	}
	if !severities[in.Severity] {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "severity must be critical|major|minor|warning"})
		return
	}
	s.mu.Lock()
	if in.SourceRef != "" {
		if id, ok := s.bySource[in.SourceRef]; ok {
			existing := s.incidents[id]
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, s.view(existing))
			return
		}
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	inc := &Incident{
		ID: "inc-" + hex.EncodeToString(b), State: "raised",
		Severity: in.Severity, Category: in.Category, Name: in.Name,
		SourceRef: in.SourceRef, Evidence: in.Evidence,
	}
	now := time.Now().UTC()
	inc.Created, inc.Updated = now, now
	s.incidents[inc.ID] = inc
	if in.SourceRef != "" {
		s.bySource[in.SourceRef] = inc.ID
	}
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "IncidentCreateEvent", s.view(inc))
	s.logger.Warn("incident raised", "id", inc.ID, "severity", inc.Severity, "name", inc.Name, "source", inc.SourceRef)
	writeJSON(w, http.StatusCreated, s.view(inc))
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	sev := r.URL.Query().Get("severity")
	s.mu.RLock()
	out := []*Incident{}
	for _, v := range s.incidents {
		if state != "" && v.State != state {
			continue
		}
		if sev != "" && v.Severity != sev {
			continue
		}
		out = append(out, s.view(v))
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	v, ok := s.incidents[chi.URLParam(r, "id")]
	var out *Incident
	if ok {
		out = s.view(v)
	}
	s.mu.RUnlock()
	if out == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "incident not found"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// patch drives the workflow: state transitions (with resolution text on
// resolve) through the TMF724 edge set.
func (s *Server) patch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State      string `json:"state"`
		Resolution string `json:"resolution,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.State == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "state required"})
		return
	}
	id := chi.URLParam(r, "id")
	s.mu.Lock()
	v, ok := s.incidents[id]
	if !ok {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "incident not found"})
		return
	}
	legal := false
	for _, to := range transitions[v.State] {
		if to == in.State {
			legal = true
		}
	}
	if !legal {
		from := v.State
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "illegal transition " + from + " → " + in.State})
		return
	}
	if in.State == "resolved" && in.Resolution == "" {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "resolving requires a resolution"})
		return
	}
	v.State = in.State
	if in.Resolution != "" {
		v.Resolution = in.Resolution
	}
	v.Updated = time.Now().UTC()
	// Closing releases the sourceRef dedup slot — a recurrence raises a
	// fresh incident rather than reviving a closed ticket.
	if in.State == "closed" && v.SourceRef != "" {
		delete(s.bySource, v.SourceRef)
	}
	cp := s.view(v)
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "IncidentStateChangeEvent", cp)
	writeJSON(w, http.StatusOK, cp)
}

func (s *Server) view(v *Incident) *Incident {
	c := *v
	c.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/incident/" + v.ID
	return &c
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
