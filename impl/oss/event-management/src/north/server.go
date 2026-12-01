// Package north serves the spine's two faces: the TMF688 event API
// (publish, query/replay, hub) and the VES 7.x collector that validates
// NF events against the vendored CommonEventFormat schema and wraps
// them as TMF688 — subscribers see one format.
package north

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/event-management/src/spine"
)

// vesSchemaRaw is the vendored ONAP CommonEventFormat 30.2.1 (draft-04)
// — the same file lives in openapi/ for humans; embedding keeps the
// binary self-contained.
//
//go:embed ves_schema.json
var vesSchemaRaw []byte

// Config for the server.
type Config struct {
	BasePath        string // e.g. /tmf-api/event/v4
	VesEnabled      bool
	VesListenerPath string // e.g. /eventListener/v7
	Logger          *slog.Logger
}

// Server is the north face.
type Server struct {
	cfg       Config
	spine     *spine.Spine
	vesSchema *jsonschema.Schema
	logger    *slog.Logger
}

// NewServer compiles the VES schema and wires the routes.
func NewServer(cfg Config, sp *spine.Spine) (*Server, error) {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/event/v4"
	}
	if cfg.VesListenerPath == "" {
		cfg.VesListenerPath = "/eventListener/v7"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{cfg: cfg, spine: sp, logger: logger}
	if cfg.VesEnabled {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(vesSchemaRaw))
		if err != nil {
			return nil, fmt.Errorf("north: parse VES schema: %w", err)
		}
		c := jsonschema.NewCompiler()
		if err := c.AddResource("ves.json", doc); err != nil {
			return nil, fmt.Errorf("north: add VES schema: %w", err)
		}
		schema, err := c.Compile("ves.json")
		if err != nil {
			return nil, fmt.Errorf("north: compile VES schema: %w", err)
		}
		s.vesSchema = schema
	}
	return s, nil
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
		r.Post("/event", s.publish)
		r.Get("/event", s.list)
		r.Post("/hub", s.subscribe)
		r.Get("/hub", s.listSubs)
		r.Delete("/hub/{id}", s.unsubscribe)
	})
	if s.cfg.VesEnabled {
		r.Post(s.cfg.VesListenerPath, s.vesIngest)
	}
	return r
}

func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	var e spine.Event
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed event", Message: err.Error()})
		return
	}
	out, err := s.spine.Publish(r.Context(), e)
	switch {
	case err == spine.ErrSaturated:
		w.Header().Set("Retry-After", "5")
		writeJSON(w, http.StatusTooManyRequests, tmfError{Code: "429", Reason: "buffer saturated — retry (TMF630 backpressure)"})
		return
	case err != nil:
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var since time.Time
	if raw := q.Get("since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "since must be RFC3339"})
			return
		}
		since = t
	}
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		limit, _ = strconv.Atoi(raw)
	}
	writeJSON(w, http.StatusOK, s.spine.List(q.Get("eventType"), since, limit))
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Callback string `json:"callback"`
		Query    string `json:"query,omitempty"` // "eventType=Prefix"
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Callback == "" {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "callback required"})
		return
	}
	prefix := strings.TrimPrefix(in.Query, "eventType=")
	if prefix == in.Query {
		prefix = ""
	}
	sub, err := s.spine.Subscribe(in.Callback, prefix)
	if err != nil {
		writeJSON(w, http.StatusConflict, tmfError{Code: "409", Reason: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) listSubs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.spine.Subscriptions())
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.spine.Unsubscribe(chi.URLParam(r, "id")) {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "subscription not found"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// vesIngest validates the VES envelope against CommonEventFormat 30.2.1
// and wraps it as a TMF688 event (eventType "VES.<domain>").
func (s *Server) vesIngest(w http.ResponseWriter, r *http.Request) {
	raw, err := jsonschema.UnmarshalJSON(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed VES payload", Message: err.Error()})
		return
	}
	if err := s.vesSchema.Validate(raw); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "VES schema validation failed", Message: err.Error()})
		return
	}
	body, _ := json.Marshal(raw)
	domain := "unknown"
	source := "ves"
	var probe struct {
		Event struct {
			CommonEventHeader struct {
				Domain          string `json:"domain"`
				ReportingEntity string `json:"reportingEntityName"`
			} `json:"commonEventHeader"`
		} `json:"event"`
	}
	if json.Unmarshal(body, &probe) == nil && probe.Event.CommonEventHeader.Domain != "" {
		domain = probe.Event.CommonEventHeader.Domain
		if probe.Event.CommonEventHeader.ReportingEntity != "" {
			source = probe.Event.CommonEventHeader.ReportingEntity
		}
	}
	out, err := s.spine.Publish(r.Context(), spine.Event{
		EventType: "VES." + domain,
		Source:    source,
		Event:     body,
	})
	if err == spine.ErrSaturated {
		w.Header().Set("Retry-After", "5")
		writeJSON(w, http.StatusTooManyRequests, tmfError{Code: "429", Reason: "buffer saturated"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"eventId": out.EventID, "wrappedAs": out.EventType})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
