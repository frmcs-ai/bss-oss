// Package north is the TMF638 service inventory: the run-time record
// of what *is*. Single-writer rule made concrete: mutations require
// the writer identity header (the OAuth2-audience placeholder until
// the authn layer lands) — everything else is a reader. Inventory
// reflects outcomes; it never drives them.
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

// RelatedEntity carries provenance refs (serviceOrder, resourceFunction, intent).
type RelatedEntity struct {
	Role string `json:"role"`
	ID   string `json:"id"`
}

// Characteristic is the TMF name/value pair.
type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Service is one inventory record.
type Service struct {
	ID              string           `json:"id"`
	Href            string           `json:"href,omitempty"`
	State           string           `json:"state"` // active | inactive | terminated
	SpecRef         string           `json:"serviceSpecificationId,omitempty"`
	Characteristics []Characteristic `json:"serviceCharacteristic,omitempty"`
	Related         []RelatedEntity  `json:"relatedEntity,omitempty"`
	Created         time.Time        `json:"serviceDate"`
	Updated         time.Time        `json:"lastUpdate"`
}

type serviceCreate struct {
	State                string `json:"state"`
	ServiceSpecification struct {
		ID string `json:"id"`
	} `json:"serviceSpecification"`
	Characteristics []Characteristic `json:"serviceCharacteristic,omitempty"`
	Related         []RelatedEntity  `json:"relatedEntity,omitempty"`
}

// Config for the server.
type Config struct {
	BasePath     string
	WriterHeader string // header carrying the writer identity
	Writer       string // the only identity allowed to mutate
	Logger       *slog.Logger
}

// Server serves the inventory.
type Server struct {
	cfg     Config
	emitter *events.Emitter
	logger  *slog.Logger

	mu       sync.RWMutex
	services map[string]*Service
}

// NewServer wires the inventory.
func NewServer(cfg Config, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/serviceInventoryManagement/v4"
	}
	if cfg.WriterHeader == "" {
		cfg.WriterHeader = "X-Writer-Id"
	}
	if cfg.Writer == "" {
		cfg.Writer = "service-ordering"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, emitter: emitter, logger: logger, services: map[string]*Service{}}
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
		r.Post("/service", s.create)
		r.Get("/service", s.list)
		r.Get("/service/{id}", s.get)
		r.Patch("/service/{id}", s.patchState)
	})
	return r
}

// writerOnly enforces the single-writer rule.
func (s *Server) writerOnly(w http.ResponseWriter, r *http.Request) bool {
	if got := r.Header.Get(s.cfg.WriterHeader); got != s.cfg.Writer {
		writeJSON(w, http.StatusForbidden, tmfError{Code: "403",
			Reason:  "inventory is single-writer (" + s.cfg.Writer + ")",
			Message: "NOC corrections go through a service order, never a direct write"})
		return false
	}
	return true
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	if !s.writerOnly(w, r) {
		return
	}
	var in serviceCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ServiceSpecification.ID == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "serviceSpecification.id required"})
		return
	}
	if in.State == "" {
		in.State = "active"
	}
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	svc := &Service{
		ID: "svc-" + hex.EncodeToString(b), State: in.State,
		SpecRef: in.ServiceSpecification.ID, Characteristics: in.Characteristics,
		Related: in.Related,
	}
	now := time.Now().UTC()
	svc.Created, svc.Updated = now, now
	s.mu.Lock()
	s.services[svc.ID] = svc
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "ServiceCreateEvent", s.view(svc))
	writeJSON(w, http.StatusCreated, s.view(svc))
}

// list supports ?relatedEntity.id= filtering — the reconciler's scoped
// read and the portal's per-order view.
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("relatedEntity.id")
	state := r.URL.Query().Get("state")
	s.mu.RLock()
	out := []*Service{}
	for _, v := range s.services {
		if state != "" && v.State != state {
			continue
		}
		if filter != "" && !relatedTo(v, filter) {
			continue
		}
		out = append(out, s.view(v))
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func relatedTo(v *Service, id string) bool {
	for _, re := range v.Related {
		if re.ID == id {
			return true
		}
	}
	return false
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	v, ok := s.services[chi.URLParam(r, "id")]
	var out *Service
	if ok {
		out = s.view(v)
	}
	s.mu.RUnlock()
	if out == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "service not found"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// patchState moves a record between active/inactive/terminated —
// writer only. Terminated records stay queryable (retention is policy,
// not an API purge).
func (s *Server) patchState(w http.ResponseWriter, r *http.Request) {
	if !s.writerOnly(w, r) {
		return
	}
	var in struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil ||
		(in.State != "active" && in.State != "inactive" && in.State != "terminated") {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "state must be active|inactive|terminated"})
		return
	}
	id := chi.URLParam(r, "id")
	s.mu.Lock()
	v, ok := s.services[id]
	if ok {
		v.State = in.State
		v.Updated = time.Now().UTC()
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "service not found"})
		return
	}
	s.emitter.Emit(r.Context(), "ServiceStateChangeEvent", map[string]string{"id": id, "state": in.State})
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "state": in.State})
}

func (s *Server) view(v *Service) *Service {
	c := *v
	c.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/service/" + v.ID
	return &c
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
