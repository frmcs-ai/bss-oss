// Package north is the TMF620 server: catalog CRUD with lifecycle
// gating, immutability after activation, and TMF688 events. The
// orderable check (`?fields=orderable`) is what product-ordering
// validates against.
package north

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/product-catalog/src/catalog"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Config for the server.
type Config struct {
	BasePath        string   // e.g. /tmf-api/productCatalogManagement/v4
	OrderableStates []string // lifecycle states eligible for ordering
	Logger          *slog.Logger
}

// Server serves the catalog.
type Server struct {
	cfg     Config
	store   *catalog.Store
	emitter *events.Emitter
	logger  *slog.Logger
}

// NewServer wires the pieces.
func NewServer(cfg Config, store *catalog.Store, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/productCatalogManagement/v4"
	}
	if len(cfg.OrderableStates) == 0 {
		cfg.OrderableStates = []string{"active", "launched"}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, store: store, emitter: emitter, logger: logger}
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
		r.Post("/productSpecification", s.createSpec)
		r.Get("/productSpecification/{id}", s.getSpec)
		r.Post("/productOfferingPrice", s.createPrice)
		r.Get("/productOfferingPrice/{id}", s.getPrice)
		r.Post("/productOffering", s.createOffering)
		r.Get("/productOffering", s.listOfferings)
		r.Get("/productOffering/{id}", s.getOffering)
		r.Patch("/{kind}/{id}", s.transition)
	})
	return r
}

// Orderable reports whether an offering's state permits ordering.
func (s *Server) Orderable(state string) bool {
	for _, st := range s.cfg.OrderableStates {
		if st == state {
			return true
		}
	}
	return false
}

func (s *Server) createSpec(w http.ResponseWriter, r *http.Request) {
	var in catalog.Spec
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || len(in.ServiceSpecRefs) == 0 {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "name and serviceSpecificationRef required"})
		return
	}
	out := s.store.CreateSpec(in)
	s.emitter.Emit(r.Context(), "ProductSpecificationCreateEvent", out)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) getSpec(w http.ResponseWriter, r *http.Request) {
	if v := s.store.GetSpec(chi.URLParam(r, "id")); v != nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "productSpecification not found"})
}

func (s *Server) createPrice(w http.ResponseWriter, r *http.Request) {
	var in catalog.Price
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed productOfferingPrice"})
		return
	}
	out, err := s.store.CreatePrice(in)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: err.Error()})
		return
	}
	s.emitter.Emit(r.Context(), "ProductOfferingPriceCreateEvent", out)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) getPrice(w http.ResponseWriter, r *http.Request) {
	if v := s.store.GetPrice(chi.URLParam(r, "id")); v != nil {
		writeJSON(w, http.StatusOK, v)
		return
	}
	writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "productOfferingPrice not found"})
}

func (s *Server) createOffering(w http.ResponseWriter, r *http.Request) {
	var in catalog.Offering
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.SpecRef == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "name and productSpecificationRef required"})
		return
	}
	out, err := s.store.CreateOffering(in)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: err.Error()})
		return
	}
	s.emitter.Emit(r.Context(), "ProductOfferingCreateEvent", out)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listOfferings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListOfferings())
}

type offeringView struct {
	*catalog.Offering
	Orderable bool `json:"orderable"`
}

func (s *Server) getOffering(w http.ResponseWriter, r *http.Request) {
	v := s.store.GetOffering(chi.URLParam(r, "id"))
	if v == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "productOffering not found"})
		return
	}
	writeJSON(w, http.StatusOK, offeringView{Offering: v, Orderable: s.Orderable(v.LifecycleStatus)})
}

// transition is the only PATCH: lifecycle moves forward, attributes of
// published versions never change (corrections are new versions).
func (s *Server) transition(w http.ResponseWriter, r *http.Request) {
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	var in map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed patch"})
		return
	}
	rawStatus, ok := in["lifecycleStatus"]
	if !ok || len(in) != 1 {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409",
			Reason: "published catalog entities are immutable — PATCH carries lifecycleStatus only; corrections are new versions"})
		return
	}
	var to string
	if err := json.Unmarshal(rawStatus, &to); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "lifecycleStatus must be a string"})
		return
	}
	if err := s.store.Transition(kind, id, to); err != nil {
		status := http.StatusConflict
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		writeJSON(w, status, tmfError{Code: "409", Reason: err.Error()})
		return
	}
	s.emitter.Emit(r.Context(), "ProductCatalogLifecycleEvent", map[string]string{"kind": kind, "id": id, "lifecycleStatus": to})
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "lifecycleStatus": to})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
