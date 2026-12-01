// Package north is the TMF641 server + orchestrator: admission,
// item dispatch to TMF664 activation, compensation on mandatory
// failure, inventory records on completion, and TMF688 events on
// every transition. Phase-1 decomposition is inline: each orderItem
// is directly activatable (the TMF633 spec-tree walk arrives with the
// service-catalog implementation).
package north

import (
	"context"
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/service-ordering/src/model"
)

// Activation is the TMF664 surface (south.Activation; faked in tests).
type Activation interface {
	Enabled() bool
	Activate(ctx context.Context, orderID string, item model.Item) (string, error)
	Deactivate(ctx context.Context, rfID string) error
}

// Inventory is the TMF638 surface (south.Inventory; faked in tests).
type Inventory interface {
	Enabled() bool
	Record(ctx context.Context, order model.Order, item model.Item) error
}

// Catalog is the optional TMF633 validation surface (south.Catalog).
type Catalog interface {
	Enabled() bool
	Orderable(ctx context.Context, specID string) (bool, error)
}

// Config for the server.
type Config struct {
	BasePath string // e.g. /tmf-api/serviceOrdering/v4
	Logger   *slog.Logger
}

// Server orchestrates service orders.
type Server struct {
	cfg       Config
	activator Activation
	inventory Inventory
	catalog   Catalog
	emitter   *events.Emitter
	logger    *slog.Logger

	mu         sync.RWMutex
	orders     map[string]*model.Order
	byExternal map[string]string // externalId → order id (idempotent create)
}

// NewServer wires the orchestrator. catalog may be nil or disabled —
// admission then skips spec validation (inline decomposition).
func NewServer(cfg Config, activator Activation, inventory Inventory, catalog Catalog, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/serviceOrdering/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, activator: activator, inventory: inventory, catalog: catalog, emitter: emitter,
		logger: logger, orders: map[string]*model.Order{}, byExternal: map[string]string{}}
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
		r.Post("/serviceOrder", s.createOrder)
		r.Get("/serviceOrder", s.listOrders)
		r.Get("/serviceOrder/{id}", s.getOrder)
		r.Post("/cancelServiceOrder", s.cancelOrder)
	})
	return r
}

type orderCreate struct {
	ExternalID string       `json:"externalId,omitempty"`
	Category   string       `json:"category,omitempty"`
	Items      []model.Item `json:"serviceOrderItem"`
}

func newID() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return "so-" + hex.EncodeToString(b)
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var in orderCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed serviceOrder", Message: err.Error()})
		return
	}
	if err := model.Validate(in.Items); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "invalid serviceOrderItem set", Message: err.Error()})
		return
	}
	if !s.activator.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, tmfError{Code: "503", Reason: "no activation endpoint configured"})
		return
	}
	// Optional TMF633 gate: specs must exist and be orderable.
	if s.catalog != nil && s.catalog.Enabled() {
		for _, it := range in.Items {
			ok, err := s.catalog.Orderable(r.Context(), it.Service.ServiceSpecification.ID)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, tmfError{Code: "502", Reason: "service catalog unavailable", Message: err.Error()})
				return
			}
			if !ok {
				writeJSON(w, http.StatusConflict, tmfError{Code: "409",
					Reason: "serviceSpecification " + it.Service.ServiceSpecification.ID + " unknown or not orderable"})
				return
			}
		}
	}

	// Idempotent create on externalId — product-ordering and intent-oss
	// replays converge on the original order.
	if in.ExternalID != "" {
		s.mu.RLock()
		existing, ok := s.byExternal[in.ExternalID]
		s.mu.RUnlock()
		if ok {
			writeJSON(w, http.StatusOK, s.render(s.get(existing)))
			return
		}
	}

	now := time.Now().UTC()
	order := &model.Order{
		ID: newID(), ExternalID: in.ExternalID, Category: in.Category,
		State: model.StateAcknowledged, Items: in.Items, Created: now, Updated: now,
	}
	for i := range order.Items {
		order.Items[i].State = model.StateAcknowledged
	}
	s.mu.Lock()
	s.orders[order.ID] = order
	if in.ExternalID != "" {
		s.byExternal[in.ExternalID] = order.ID
	}
	s.mu.Unlock()
	s.emitter.Emit(r.Context(), "ServiceOrderCreateEvent", s.render(order))

	s.dispatch(r.Context(), order)
	final := s.get(order.ID)
	status := http.StatusCreated
	writeJSON(w, status, s.render(final))
}

// dispatch drives every item through activation, then applies the
// rollup. A mandatory failure compensates: already-activated items in
// the order are deactivated (partial fulfilment is never silently left
// behind — README compensation rule).
func (s *Server) dispatch(ctx context.Context, order *model.Order) {
	s.setOrderState(ctx, order.ID, model.StateInProgress)

	mandatoryFailed := false
	for i := range order.Items {
		item := &order.Items[i]
		s.setItemState(order.ID, item.ID, model.StateInProgress, "", "")
		rfID, err := s.activator.Activate(ctx, order.ID, *item)
		if err != nil {
			s.logger.Error("activation failed", "order", order.ID, "item", item.ID, "err", err)
			s.setItemState(order.ID, item.ID, model.StateFailed, "", err.Error())
			if !item.Optional {
				mandatoryFailed = true
				break
			}
			continue
		}
		s.setItemState(order.ID, item.ID, model.StateCompleted, rfID, "")
	}

	current := s.get(order.ID)
	if mandatoryFailed {
		s.compensate(ctx, current)
	} else {
		// Record completed items in inventory (log-only when unwired).
		for _, it := range current.Items {
			if it.State != model.StateCompleted {
				continue
			}
			if !s.inventory.Enabled() {
				s.logger.Info("inventory unwired — log-only record", "order", current.ID, "item", it.ID, "rf", it.RfRef)
				continue
			}
			if err := s.inventory.Record(ctx, *current, it); err != nil {
				s.logger.Warn("inventory record failed", "order", current.ID, "item", it.ID, "err", err)
			}
		}
	}
	s.setOrderState(ctx, order.ID, model.Rollup(s.get(order.ID).Items))
}

// compensate deactivates every already-activated item and cancels the
// not-yet-dispatched ones.
func (s *Server) compensate(ctx context.Context, order *model.Order) {
	for _, it := range order.Items {
		switch it.State {
		case model.StateCompleted:
			if err := s.activator.Deactivate(ctx, it.RfRef); err != nil {
				s.logger.Warn("compensation deactivate failed", "order", order.ID, "item", it.ID, "err", err)
				continue
			}
			s.setItemState(order.ID, it.ID, model.StateCancelled, "", "compensated after mandatory item failure")
		case model.StateAcknowledged:
			s.setItemState(order.ID, it.ID, model.StateCancelled, "", "not dispatched — order failed")
		}
	}
	s.emitter.Emit(ctx, "ServiceOrderCompensatedEvent", s.render(s.get(order.ID)))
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
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "serviceOrder not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.render(o))
}

// cancelOrder is the TMF641 cancel task: deactivates whatever the
// order activated and marks it cancelled. Terminal orders other than
// completed are rejected.
func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ServiceOrder struct {
			ID string `json:"id"`
		} `json:"serviceOrder"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ServiceOrder.ID == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "serviceOrder.id required"})
		return
	}
	order := s.get(in.ServiceOrder.ID)
	if order == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "serviceOrder not found"})
		return
	}
	switch order.State {
	case model.StateFailed, model.StateCancelled:
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "serviceOrder is terminal (" + string(order.State) + ")"})
		return
	}
	for _, it := range order.Items {
		if it.State == model.StateCompleted && it.RfRef != "" {
			if err := s.activator.Deactivate(r.Context(), it.RfRef); err != nil {
				s.logger.Warn("cancel deactivate failed", "order", order.ID, "item", it.ID, "err", err)
				continue
			}
		}
		s.setItemState(order.ID, it.ID, model.StateCancelled, "", "order cancelled")
	}
	s.setOrderState(r.Context(), order.ID, model.StateCancelled)
	writeJSON(w, http.StatusOK, s.render(s.get(order.ID)))
}

func (s *Server) get(id string) *model.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return nil
	}
	c := *o
	c.Items = append([]model.Item{}, o.Items...)
	return &c
}

func (s *Server) setOrderState(ctx context.Context, id string, st model.State) {
	s.mu.Lock()
	o, ok := s.orders[id]
	changed := ok && o.State != st
	if changed {
		o.State = st
		o.Updated = time.Now().UTC()
	}
	s.mu.Unlock()
	if changed {
		s.emitter.Emit(ctx, "ServiceOrderStateChangeEvent", map[string]interface{}{"id": id, "state": st})
	}
}

func (s *Server) setItemState(orderID, itemID string, st model.State, rfRef, failure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[orderID]
	if !ok {
		return
	}
	for i := range o.Items {
		if o.Items[i].ID == itemID {
			o.Items[i].State = st
			if rfRef != "" {
				o.Items[i].RfRef = rfRef
			}
			if failure != "" {
				o.Items[i].Failure = failure
			}
			o.Updated = time.Now().UTC()
			return
		}
	}
}

func (s *Server) render(o *model.Order) *model.Order {
	out := *o
	out.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/serviceOrder/" + o.ID
	return &out
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
