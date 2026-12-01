// Package north assembles the MnS producer surface under the
// /3GPPManagement base path: Provisioning MnS (generic MOI registry —
// the binding intent-oss writes IntentExpectation MOIs to), Fault MnS
// (alarms + subscriptions), and an explicit 501 for the Performance
// MnS (this studio's metrics path is the exporters pipeline; the
// file-based Perf MnS is NOC-integration scope).
package north

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/fault"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/nrm"
)

// Config for the server.
type Config struct {
	BasePath     string // e.g. /3GPPManagement
	Provisioning bool
	Fault        bool
	Performance  bool // mounted as 501 when true (declared, unimplemented)
	Logger       *slog.Logger
}

// Server serves the MnS surface.
type Server struct {
	cfg     Config
	moi     *nrm.Store
	alarms  *fault.Cache
	emitter *events.Emitter
	logger  *slog.Logger
}

// NewServer wires the pieces.
func NewServer(cfg Config, moi *nrm.Store, alarms *fault.Cache, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/3GPPManagement"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, moi: moi, alarms: alarms, emitter: emitter, logger: logger}
}

type mnsError struct {
	Error struct {
		ErrorInfo string `json:"errorInfo"`
	} `json:"error"`
}

func errBody(msg string) mnsError {
	var e mnsError
	e.Error.ErrorInfo = msg
	return e
}

// Router builds the chi router.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		if s.cfg.Provisioning {
			r.Put("/ProvMnS/{className}/{id}", s.putMOI)
			r.Get("/ProvMnS/{className}/{id}", s.getMOI)
			r.Get("/ProvMnS/{className}", s.listMOI)
			r.Delete("/ProvMnS/{className}/{id}", s.deleteMOI)
		}
		if s.cfg.Fault {
			r.Post("/FaultMnS/alarms", s.notifyAlarm)
			r.Get("/FaultMnS/alarms", s.listAlarms)
			r.Patch("/FaultMnS/alarms/{alarmId}", s.ackAlarm)
			r.Post("/FaultMnS/subscriptions", s.subscribe)
			r.Delete("/FaultMnS/subscriptions/{id}", s.unsubscribe)
		}
		if s.cfg.Performance {
			r.HandleFunc("/PerfMnS", s.perfNotImplemented)
			r.HandleFunc("/PerfMnS/*", s.perfNotImplemented)
		}
	})
	return r
}

func (s *Server) perfNotImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, errBody(
		"Performance MnS is not implemented in this generation — TS 28.552 counters flow "+
			"through the exporters pipeline (Prometheus); see impl/oss/mns-northbound/README.md"))
}

// putMOI upserts a managed object instance (TS 28.532 createMOI /
// modifyMOIAttributes collapsed onto idempotent PUT).
func (s *Server) putMOI(w http.ResponseWriter, r *http.Request) {
	class, id := chi.URLParam(r, "className"), chi.URLParam(r, "id")
	attrs, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || len(attrs) == 0 || !json.Valid(attrs) {
		writeJSON(w, http.StatusBadRequest, errBody("body must be a JSON attribute document"))
		return
	}
	existed := s.moi.Put(class, id, attrs)
	eventType := "MOICreationEvent"
	status := http.StatusCreated
	if existed {
		eventType = "MOIAttributeValueChangeEvent"
		status = http.StatusOK
	}
	s.emitEvent(r.Context(), eventType, class, id)
	writeJSON(w, status, s.moi.Get(class, id))
}

func (s *Server) getMOI(w http.ResponseWriter, r *http.Request) {
	m := s.moi.Get(chi.URLParam(r, "className"), chi.URLParam(r, "id"))
	if m == nil {
		writeJSON(w, http.StatusNotFound, errBody("MOI not found"))
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) listMOI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.moi.List(chi.URLParam(r, "className")))
}

func (s *Server) deleteMOI(w http.ResponseWriter, r *http.Request) {
	class, id := chi.URLParam(r, "className"), chi.URLParam(r, "id")
	if !s.moi.Delete(class, id) {
		writeJSON(w, http.StatusNotFound, errBody("MOI not found"))
		return
	}
	s.emitEvent(r.Context(), "MOIDeletionEvent", class, id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) emitEvent(ctx context.Context, eventType, class, id string) {
	s.emitter.Emit(ctx, eventType, map[string]string{"className": class, "moiId": id})
}

func (s *Server) notifyAlarm(w http.ResponseWriter, r *http.Request) {
	var a fault.Alarm
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("malformed alarm: "+err.Error()))
		return
	}
	out, err := s.alarms.Notify(r.Context(), a)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listAlarms(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, s.alarms.List(q.Get("perceivedSeverity"), q.Get("ackState")))
}

func (s *Server) ackAlarm(w http.ResponseWriter, r *http.Request) {
	a := s.alarms.Ack(r.Context(), chi.URLParam(r, "alarmId"))
	if a == nil {
		writeJSON(w, http.StatusNotFound, errBody("alarm not found"))
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConsumerReference string `json:"consumerReference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ConsumerReference == "" {
		writeJSON(w, http.StatusBadRequest, errBody("consumerReference required"))
		return
	}
	id, err := s.alarms.Subscribe(in.ConsumerReference)
	if err != nil {
		writeJSON(w, http.StatusConflict, errBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "consumerReference": in.ConsumerReference})
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.alarms.Unsubscribe(chi.URLParam(r, "id")) {
		writeJSON(w, http.StatusNotFound, errBody("subscription not found"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
