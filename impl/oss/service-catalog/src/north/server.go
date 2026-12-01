// Package north is the TMF633 service catalog: the CFS→RFS spec tree
// service-ordering decomposes against. Specs carry
// serviceSpecRelationship links (composedOf | dependsOn); published
// versions are immutable (corrections are new versions) and only
// active/launched specs are orderable — the same catalog rules as
// TMF620, applied to the service layer.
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

var lifecycleOrder = []string{"inStudy", "inDesign", "inTest", "active", "launched", "retired", "obsolete"}

func lifecycleIndex(s string) int {
	for i, v := range lifecycleOrder {
		if v == s {
			return i
		}
	}
	return -1
}

// Relationship links two serviceSpecifications.
type Relationship struct {
	Type string `json:"relationshipType"` // composedOf | dependsOn
	ID   string `json:"id"`               // target spec id
}

// Spec is a serviceSpecification.
type Spec struct {
	ID              string         `json:"id"`
	Href            string         `json:"href,omitempty"`
	Name            string         `json:"name"`
	Version         string         `json:"version,omitempty"`
	LifecycleStatus string         `json:"lifecycleStatus"`
	Relationships   []Relationship `json:"serviceSpecRelationship,omitempty"`
	Created         time.Time      `json:"created"`
	Updated         time.Time      `json:"lastUpdate"`
	Orderable       bool           `json:"orderable"`
}

// Config for the server.
type Config struct {
	BasePath        string
	OrderableStates []string
	Logger          *slog.Logger
}

// Server serves the spec tree.
type Server struct {
	cfg     Config
	emitter *events.Emitter
	logger  *slog.Logger

	mu    sync.RWMutex
	specs map[string]*Spec
}

// NewServer wires the catalog.
func NewServer(cfg Config, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/serviceCatalogManagement/v4"
	}
	if len(cfg.OrderableStates) == 0 {
		cfg.OrderableStates = []string{"active", "launched"}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, emitter: emitter, logger: logger, specs: map[string]*Spec{}}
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
		r.Post("/serviceSpecification", s.create)
		r.Get("/serviceSpecification", s.list)
		r.Get("/serviceSpecification/{id}", s.get)
		r.Patch("/serviceSpecification/{id}", s.transition)
	})
	return r
}

func (s *Server) orderable(state string) bool {
	for _, st := range s.cfg.OrderableStates {
		if st == state {
			return true
		}
	}
	return false
}

// create accepts a client-supplied id (specs are designed with stable
// ids — "cfs-gold-broadband" — so orders can reference them) or mints
// one. Relationship targets must resolve: dangling links are
// publish-time bugs.
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var in Spec
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "name required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.ID == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		in.ID = "cfs-" + hex.EncodeToString(b)
	}
	if _, exists := s.specs[in.ID]; exists {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "serviceSpecification id already exists — published versions are immutable"})
		return
	}
	for _, rel := range in.Relationships {
		if rel.Type != "composedOf" && rel.Type != "dependsOn" {
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "relationshipType must be composedOf|dependsOn"})
			return
		}
		if _, ok := s.specs[rel.ID]; !ok {
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "serviceSpecRelationship target " + rel.ID + " does not resolve"})
			return
		}
	}
	if in.LifecycleStatus == "" {
		in.LifecycleStatus = "inDesign"
	}
	now := time.Now().UTC()
	in.Created, in.Updated = now, now
	cp := in
	s.specs[in.ID] = &cp
	s.emitter.Emit(r.Context(), "ServiceSpecificationCreateEvent", s.view(&cp))
	writeJSON(w, http.StatusCreated, s.view(&cp))
}

func (s *Server) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	out := make([]*Spec, 0, len(s.specs))
	for _, v := range s.specs {
		out = append(out, s.view(v))
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	v, ok := s.specs[chi.URLParam(r, "id")]
	var out *Spec
	if ok {
		out = s.view(v)
	}
	s.mu.RUnlock()
	if out == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "serviceSpecification not found"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// transition: lifecycle forward only; attributes immutable once active.
func (s *Server) transition(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed patch"})
		return
	}
	raw, ok := in["lifecycleStatus"]
	if !ok || len(in) != 1 {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "published specs are immutable — PATCH carries lifecycleStatus only"})
		return
	}
	var to string
	_ = json.Unmarshal(raw, &to)
	s.mu.Lock()
	v, exists := s.specs[id]
	if exists {
		fi, ti := lifecycleIndex(v.LifecycleStatus), lifecycleIndex(to)
		if fi < 0 || ti <= fi {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "illegal lifecycle transition " + v.LifecycleStatus + " → " + to})
			return
		}
		v.LifecycleStatus = to
		v.Updated = time.Now().UTC()
	}
	s.mu.Unlock()
	if !exists {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "serviceSpecification not found"})
		return
	}
	s.emitter.Emit(r.Context(), "ServiceSpecificationLifecycleEvent", map[string]string{"id": id, "lifecycleStatus": to})
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "lifecycleStatus": to})
}

func (s *Server) view(v *Spec) *Spec {
	c := *v
	c.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/serviceSpecification/" + v.ID
	c.Orderable = s.orderable(v.LifecycleStatus)
	return &c
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
