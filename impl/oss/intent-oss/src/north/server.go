// Package north is the TMF921 Intent Management server: admission
// (validation + conflict check), decomposition dispatch, lifecycle
// endpoints, intentReports, and the hub.
package north

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/store"
)

// ServiceOrders is the TMF641 delegation surface (south.ServiceOrders;
// faked in tests).
type ServiceOrders interface {
	Enabled() bool
	Create(ctx context.Context, intentID string, exps []model.Expectation) (string, error)
	Cancel(ctx context.Context, orderID string) error
}

// Mns is the TS 28.312 MOI surface (south.Mns; faked in tests).
type Mns interface {
	Enabled() bool
	Put(ctx context.Context, intentID string, e model.Expectation) error
	Delete(ctx context.Context, intentID, expID string) error
}

// Config for the TMF921 server.
type Config struct {
	BasePath       string // e.g. /tmf-api/intent/v4
	ConflictPolicy string // reject | negotiate (negotiate degrades to reject in Phase-1, logged)
	ConflictDetect bool
	Logger         *slog.Logger
}

// Server wires admission → decomposition → lifecycle.
type Server struct {
	cfg     Config
	store   *store.Store
	orders  ServiceOrders
	mns     Mns
	emitter *events.Emitter
	logger  *slog.Logger
}

// NewServer builds the server.
func NewServer(cfg Config, st *store.Store, orders ServiceOrders, mns Mns, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/intent/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.ConflictPolicy == "negotiate" {
		logger.Warn("conflict policy 'negotiate' not implemented in Phase-1; behaving as 'reject'")
		cfg.ConflictPolicy = "reject"
	}
	return &Server{cfg: cfg, store: st, orders: orders, mns: mns, emitter: emitter, logger: logger}
}

type tmfError struct {
	Code    string   `json:"code"`
	Reason  string   `json:"reason"`
	Message string   `json:"message,omitempty"`
	Refs    []string `json:"conflictingExpectationIds,omitempty"`
}

type intentCreate struct {
	Name         string              `json:"name"`
	Expectations []model.Expectation `json:"intentExpectation"`
}

// Router builds the chi router.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Post("/intent", s.createIntent)
		r.Get("/intent", s.listIntents)
		r.Get("/intent/{id}", s.getIntent)
		r.Patch("/intent/{id}", s.patchIntent)
		r.Delete("/intent/{id}", s.deleteIntent)
		r.Get("/intent/{id}/intentReport", s.listReports)
		r.Post("/hub", s.subscribe)
		r.Delete("/hub/{id}", s.unsubscribe)
	})
	return r
}

func (s *Server) createIntent(w http.ResponseWriter, r *http.Request) {
	var in intentCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed intent", Message: err.Error()})
		return
	}
	if err := model.Validate(in.Expectations); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "invalid intentExpectation set", Message: err.Error()})
		return
	}
	// Service expectations need a delegation target.
	if hasType(in.Expectations, model.ExpectationService) && !s.orders.Enabled() {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "service expectations unsupported: no service-ordering endpoint configured"})
		return
	}
	if hasType(in.Expectations, model.ExpectationNetworkKpi) && !s.mns.Enabled() {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "networkKpi expectations unsupported: no MnS endpoint configured"})
		return
	}
	// Conflict check against every non-terminal intent.
	if s.cfg.ConflictDetect {
		for _, active := range s.store.List() {
			if hits := model.ConflictsWith(in.Expectations, active); len(hits) > 0 {
				writeJSON(w, http.StatusConflict, tmfError{
					Code: "409", Reason: "intent conflicts with active intent " + active.ID,
					Refs: hits,
				})
				return
			}
		}
	}

	intent := s.store.CreateIntent(in.Name, in.Expectations, model.StateReceived)
	s.transition(r.Context(), intent.ID, model.StateAcknowledged)

	if ok := s.decompose(r.Context(), intent.ID, in.Expectations); !ok {
		s.transition(r.Context(), intent.ID, model.StateFailed)
		writeJSON(w, http.StatusInternalServerError, tmfError{Code: "500", Reason: "decomposition failed", Message: "see intent state=failed"})
		return
	}
	final := s.transition(r.Context(), intent.ID, model.StateInProgress)
	s.report(final, "inProgress", nil)
	writeJSON(w, http.StatusCreated, s.render(final))
}

// decompose dispatches both expectation classes; false on any failure
// (never partially accepted silently — the caller marks failed).
func (s *Server) decompose(ctx context.Context, intentID string, exps []model.Expectation) bool {
	var svc, kpi []model.Expectation
	for _, e := range exps {
		switch e.Type {
		case model.ExpectationService:
			svc = append(svc, e)
		case model.ExpectationNetworkKpi:
			kpi = append(kpi, e)
		}
	}
	if len(svc) > 0 {
		orderID, err := s.orders.Create(ctx, intentID, svc)
		if err != nil {
			s.logger.Error("service delegation failed", "intent", intentID, "err", err)
			return false
		}
		s.store.SetServiceOrder(intentID, orderID)
	}
	for _, e := range kpi {
		if err := s.mns.Put(ctx, intentID, e); err != nil {
			s.logger.Error("MOI write failed", "intent", intentID, "expectation", e.ID, "err", err)
			return false
		}
	}
	return true
}

func (s *Server) listIntents(w http.ResponseWriter, _ *http.Request) {
	all := s.store.List()
	out := make([]interface{}, 0, len(all))
	for _, in := range all {
		out = append(out, s.render(in))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getIntent(w http.ResponseWriter, r *http.Request) {
	in := s.store.Get(chi.URLParam(r, "id"))
	if in == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "intent not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.render(in))
}

// patchIntent replaces the expectation set and re-decomposes (the MOI
// writes are UPSERTs; removed expectations get their MOIs deleted).
func (s *Server) patchIntent(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	existing := s.store.Get(id)
	if existing == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "intent not found"})
		return
	}
	if existing.State.Terminal() {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: "intent is terminal (" + string(existing.State) + ")"})
		return
	}
	var in intentCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed patch", Message: err.Error()})
		return
	}
	if err := model.Validate(in.Expectations); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "invalid intentExpectation set", Message: err.Error()})
		return
	}
	if ok := s.decompose(r.Context(), id, in.Expectations); !ok {
		writeJSON(w, http.StatusInternalServerError, tmfError{Code: "500", Reason: "re-decomposition failed"})
		return
	}
	// Delete MOIs for expectations dropped by the patch.
	kept := map[string]bool{}
	for _, e := range in.Expectations {
		kept[e.ID] = true
	}
	for _, e := range existing.Expectations {
		if e.Type == model.ExpectationNetworkKpi && !kept[e.ID] {
			if err := s.mns.Delete(r.Context(), id, e.ID); err != nil {
				s.logger.Warn("stale MOI cleanup failed", "intent", id, "expectation", e.ID, "err", err)
			}
		}
	}
	updated := s.store.UpdateExpectations(id, in.Expectations)
	if updated.State == model.StateFulfilled || updated.State == model.StateDegraded {
		updated, _ = transitionStore(s.store, id, model.StateInProgress)
	}
	s.notify(r.Context(), "IntentAttributeValueChangeEvent", updated)
	writeJSON(w, http.StatusOK, s.render(updated))
}

func (s *Server) deleteIntent(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in := s.store.Get(id)
	if in == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "intent not found"})
		return
	}
	if in.ServiceOrder != "" {
		if err := s.orders.Cancel(r.Context(), in.ServiceOrder); err != nil {
			s.logger.Warn("order cancellation failed; proceeding with removal", "intent", id, "order", in.ServiceOrder, "err", err)
		}
	}
	for _, e := range in.Expectations {
		if e.Type == model.ExpectationNetworkKpi {
			if err := s.mns.Delete(r.Context(), id, e.ID); err != nil {
				s.logger.Warn("MOI removal failed", "intent", id, "expectation", e.ID, "err", err)
			}
		}
	}
	in.State = model.StateRemoved
	s.notify(r.Context(), "IntentStateChangeEvent", in)
	s.store.Delete(id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if s.store.Get(id) == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "intent not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.store.Reports(id))
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Callback string `json:"callback"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Callback == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "callback required"})
		return
	}
	id := s.store.Subscribe(in.Callback)
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "callback": in.Callback})
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.store.Unsubscribe(chi.URLParam(r, "id")) {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "subscription not found"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// transition moves state, emits the spine event, and notifies hub
// listeners — every transition, no exceptions.
func (s *Server) transition(ctx context.Context, id string, to model.State) *model.Intent {
	in, err := transitionStore(s.store, id, to)
	if err != nil {
		s.logger.Error("transition failed", "intent", id, "to", to, "err", err)
		return s.store.Get(id)
	}
	s.notify(ctx, "IntentStateChangeEvent", in)
	return in
}

func transitionStore(st *store.Store, id string, to model.State) (*model.Intent, error) {
	return st.Transition(id, to)
}

// notify fans out on the TMF688 spine and to hub subscribers.
func (s *Server) notify(ctx context.Context, eventType string, in *model.Intent) {
	payload := s.render(in)
	s.emitter.Emit(ctx, eventType, payload)
	body, _ := json.Marshal(map[string]interface{}{"eventType": eventType, "event": map[string]interface{}{"intent": payload}})
	for _, cb := range s.store.Subscribers() {
		go func(cb string) {
			cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(cctx, http.MethodPost, cb, bytes.NewReader(body))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				s.logger.Warn("hub notification failed", "callback", cb, "err", err)
				return
			}
			_ = resp.Body.Close()
		}(cb)
	}
	_ = ctx
}

func (s *Server) report(in *model.Intent, fulfilment string, exps []model.ExpectationReport) {
	s.store.AddReport(in.ID, model.Report{
		Timestamp:      time.Now().UTC(),
		FulfilmentInfo: fulfilment,
		Expectations:   exps,
	})
}

func (s *Server) render(in *model.Intent) *model.Intent {
	out := *in
	out.Href = strings.TrimRight(s.cfg.BasePath, "/") + "/intent/" + in.ID
	return &out
}

func hasType(exps []model.Expectation, t string) bool {
	for _, e := range exps {
		if e.Type == t {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
