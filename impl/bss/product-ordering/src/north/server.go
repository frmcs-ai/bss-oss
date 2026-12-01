// Package north is the TMF622 order capture: validate against the
// TMF620 catalog (offering exists + orderable, quoted price resolves),
// decompose the productSpec's CFS refs into one TMF641 serviceOrder,
// and roll the outcome back up to TMF622 state. The provenance chain
// starts here: productOrder id rides as the serviceOrder externalId.
package north

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Catalog is the TMF620 validation surface (south.Catalog; faked in tests).
type Catalog interface {
	Offering(ctx context.Context, id string) (*OfferingView, error)
	Spec(ctx context.Context, id string) (*SpecView, error)
	PriceExists(ctx context.Context, id string) (bool, error)
}

// OfferingView is the subset of TMF620 productOffering the order needs.
type OfferingView struct {
	ID        string   `json:"id"`
	Orderable bool     `json:"orderable"`
	SpecRef   string   `json:"productSpecificationRef"`
	PriceRefs []string `json:"productOfferingPriceRef"`
	State     string   `json:"lifecycleStatus"`
}

// SpecView is the subset of productSpecification the decomposer needs.
type SpecView struct {
	ID              string   `json:"id"`
	ServiceSpecRefs []string `json:"serviceSpecificationRef"`
}

// Ordering is the TMF641 delegation surface (south.Ordering; faked in tests).
type Ordering interface {
	// Create posts one serviceOrder (externalId = productOrder id) and
	// returns (serviceOrderID, finalState) — service-ordering dispatches
	// synchronously in Phase-1.
	Create(ctx context.Context, productOrderID string, items []ServiceOrderItem) (string, string, error)
}

// ServiceOrderItem is the decomposed TMF641 item payload.
type ServiceOrderItem struct {
	ID      string `json:"id"`
	Action  string `json:"action"`
	Service struct {
		ServiceSpecification struct {
			ID string `json:"id"`
		} `json:"serviceSpecification"`
		Characteristics []Characteristic `json:"serviceCharacteristic,omitempty"`
	} `json:"service"`
}

// Characteristic is the TMF name/value pair.
type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Order states (TMF622 subset).
const (
	stateAcknowledged = "acknowledged"
	stateCompleted    = "completed"
	statePartial      = "partial"
	stateFailed       = "failed"
	stateInProgress   = "inProgress"
)

// Order is the stored productOrder.
type Order struct {
	ID           string           `json:"id"`
	Href         string           `json:"href,omitempty"`
	ExternalID   string           `json:"externalId,omitempty"`
	State        string           `json:"state"`
	OfferingRef  string           `json:"productOfferingRef"`
	PriceRef     string           `json:"productOfferingPriceRef,omitempty"`
	Chars        []Characteristic `json:"productCharacteristic,omitempty"`
	ServiceOrder string           `json:"serviceOrderRef,omitempty"`
	Created      time.Time        `json:"orderDate"`
	Updated      time.Time        `json:"lastUpdate"`
}

// Config for the server.
type Config struct {
	BasePath string // e.g. /tmf-api/productOrderingManagement/v4
	Logger   *slog.Logger
}

// Server captures and delegates product orders.
type Server struct {
	cfg      Config
	catalog  Catalog
	ordering Ordering
	emitter  *events.Emitter
	logger   *slog.Logger

	mu         sync.RWMutex
	orders     map[string]*Order
	byExternal map[string]string
}

// NewServer wires the pieces.
func NewServer(cfg Config, cat Catalog, ord Ordering, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/productOrderingManagement/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, catalog: cat, ordering: ord, emitter: emitter, logger: logger,
		orders: map[string]*Order{}, byExternal: map[string]string{}}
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
		r.Post("/productOrder", s.createOrder)
		r.Get("/productOrder", s.listOrders)
		r.Get("/productOrder/{id}", s.getOrder)
	})
	return r
}

type orderCreate struct {
	ExternalID  string           `json:"externalId,omitempty"`
	OfferingRef string           `json:"productOfferingRef"`
	PriceRef    string           `json:"productOfferingPriceRef,omitempty"`
	Chars       []Characteristic `json:"productCharacteristic,omitempty"`
}

func newID() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return "po-" + hex.EncodeToString(b)
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var in orderCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.OfferingRef == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "productOfferingRef required"})
		return
	}

	// Channel-retry idempotency on externalId.
	if in.ExternalID != "" {
		s.mu.RLock()
		existing, ok := s.byExternal[in.ExternalID]
		s.mu.RUnlock()
		if ok {
			writeJSON(w, http.StatusOK, s.render(s.get(existing)))
			return
		}
	}

	// Validation against the catalog.
	offering, err := s.catalog.Offering(r.Context(), in.OfferingRef)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "productOffering unresolvable", Message: err.Error()})
		return
	}
	if !offering.Orderable {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409",
			Reason: "productOffering not orderable (lifecycleStatus=" + offering.State + ")"})
		return
	}
	if in.PriceRef != "" {
		ok, err := s.catalog.PriceExists(r.Context(), in.PriceRef)
		if err != nil || !ok {
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "quoted productOfferingPrice unresolvable"})
			return
		}
		quoted := false
		for _, p := range offering.PriceRefs {
			if p == in.PriceRef {
				quoted = true
			}
		}
		if !quoted {
			writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "quoted price does not belong to the offering"})
			return
		}
	}
	spec, err := s.catalog.Spec(r.Context(), offering.SpecRef)
	if err != nil || len(spec.ServiceSpecRefs) == 0 {
		writeJSON(w, http.StatusBadGateway, tmfError{Code: "502", Reason: "productSpecification unresolvable or carries no CFS refs"})
		return
	}

	now := time.Now().UTC()
	order := &Order{
		ID: newID(), ExternalID: in.ExternalID, State: stateAcknowledged,
		OfferingRef: in.OfferingRef, PriceRef: in.PriceRef, Chars: in.Chars,
		Created: now, Updated: now,
	}
	s.mu.Lock()
	s.orders[order.ID] = order
	if in.ExternalID != "" {
		s.byExternal[in.ExternalID] = order.ID
	}
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "ProductOrderCreateEvent", s.render(order))

	// Decompose: one TMF641 item per CFS ref, product characteristics
	// passed through verbatim (the activation vocabulary flows down).
	items := make([]ServiceOrderItem, 0, len(spec.ServiceSpecRefs))
	for i, cfs := range spec.ServiceSpecRefs {
		var it ServiceOrderItem
		it.ID = strconv.Itoa(i + 1)
		it.Action = "add"
		it.Service.ServiceSpecification.ID = cfs
		it.Service.Characteristics = in.Chars
		items = append(items, it)
	}
	soID, soState, err := s.ordering.Create(r.Context(), order.ID, items)
	if err != nil {
		s.setState(r.Context(), order.ID, stateFailed, "")
		writeJSON(w, http.StatusBadGateway, tmfError{Code: "502", Reason: "service ordering delegation failed", Message: err.Error()})
		return
	}

	// Rollup: service-ordering dispatched synchronously; map its final
	// state onto TMF622.
	final := stateInProgress
	switch soState {
	case "completed":
		final = stateCompleted
	case "partial":
		final = statePartial
	case "failed", "cancelled":
		final = stateFailed
	}
	s.setState(r.Context(), order.ID, final, soID)
	writeJSON(w, http.StatusCreated, s.render(s.get(order.ID)))
}

func (s *Server) listOrders(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	out := make([]interface{}, 0, len(s.orders))
	for _, o := range s.orders {
		out = append(out, s.render(o))
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	o := s.get(chi.URLParam(r, "id"))
	if o == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "productOrder not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.render(o))
}

func (s *Server) get(id string) *Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if o, ok := s.orders[id]; ok {
		c := *o
		return &c
	}
	return nil
}

func (s *Server) setState(ctx context.Context, id, state, soRef string) {
	s.mu.Lock()
	if o, ok := s.orders[id]; ok {
		o.State = state
		if soRef != "" {
			o.ServiceOrder = soRef
		}
		o.Updated = time.Now().UTC()
	}
	s.mu.Unlock()
	s.emitter.Emit(ctx, "ProductOrderStateChangeEvent", map[string]string{"id": id, "state": state})
}

func (s *Server) render(o *Order) *Order {
	out := *o
	out.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/productOrder/" + o.ID
	return &out
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
