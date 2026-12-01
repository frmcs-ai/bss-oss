package north

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// Provisioner is the south side seen from the server (satisfied by
// south.Nudr; faked in tests).
type Provisioner interface {
	Provision(ctx context.Context, p mapping.SubscriberProfile, provRef string) error
}

// Config for the TMF664 server.
type Config struct {
	BasePath         string // e.g. "/tmf-api/resourceFunctionActivation/v4"
	IdempotencyKey   string // request header carrying the client's key; "" disables
	ProvenanceHeader string // request header carrying the order ref; default X-Provenance-Ref
	Logger           *slog.Logger
}

// Server is the TMF664 Resource Function Activation server. Phase-1
// scope: the resourceFunction task resource (create / read / patch /
// delete). monitor, heal, scale, migrate, and hub answer 501 with a
// pointer here — declared-but-unimplemented beats silently absent.
type Server struct {
	cfg     Config
	store   *Store
	south   Provisioner
	emitter *events.Emitter
	logger  *slog.Logger
}

// NewServer wires the pieces.
func NewServer(cfg Config, store *Store, south Provisioner, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/resourceFunctionActivation/v4"
	}
	if cfg.ProvenanceHeader == "" {
		cfg.ProvenanceHeader = "X-Provenance-Ref"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, store: store, south: south, emitter: emitter, logger: logger}
}

// resourceFunction is the wire shape served north (TMF664 subset).
type resourceFunction struct {
	ID                  string           `json:"id,omitempty"`
	Href                string           `json:"href,omitempty"`
	Name                string           `json:"name,omitempty"`
	AdministrativeState string           `json:"administrativeState,omitempty"` // locked | unlocked | shutdown
	OperationalState    string           `json:"operationalState,omitempty"`    // enable | disable
	Characteristics     []Characteristic `json:"resourceCharacteristic,omitempty"`
	Type                string           `json:"@type,omitempty"`
}

// tmfError is the TMF630 error body.
type tmfError struct {
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty"`
}

// Router builds the chi router for the configured base path.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Post("/resourceFunction", s.createRF)
		r.Get("/resourceFunction", s.listRF)
		r.Get("/resourceFunction/{id}", s.getRF)
		r.Patch("/resourceFunction/{id}", s.patchRF)
		r.Delete("/resourceFunction/{id}", s.deleteRF)
		for _, task := range []string{"monitor", "heal", "scale", "migrate", "hub"} {
			r.HandleFunc("/"+task, s.notImplemented)
			r.HandleFunc("/"+task+"/*", s.notImplemented)
		}
	})
	return r
}

func (s *Server) notImplemented(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotImplemented, tmfError{
		Code:   "501",
		Reason: "TMF664 task resource not implemented in this gateway generation",
		Message: "resourceFunction create/read/patch/delete is the Phase-1 surface — see " +
			"impl/oss/provisioning-gateway/README.md",
	})
}

func (s *Server) createRF(w http.ResponseWriter, r *http.Request) {
	var in resourceFunction
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed resourceFunction", Message: err.Error()})
		return
	}
	profile, err := ProfileFromCharacteristics(in.Characteristics)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "invalid resourceCharacteristic set", Message: err.Error()})
		return
	}

	provRef := r.Header.Get(s.cfg.ProvenanceHeader)
	var idemKey string
	if s.cfg.IdempotencyKey != "" {
		idemKey = r.Header.Get(s.cfg.IdempotencyKey)
	}
	rec, created := s.store.Create(idemKey, Record{
		Name:            in.Name,
		Characteristics: redactAuth(in.Characteristics),
		Profile:         profile,
		ProvRef:         provRef,
	})
	if !created {
		// Idempotent replay: acknowledge the original activation.
		writeJSON(w, http.StatusOK, s.render(rec))
		return
	}

	if err := s.south.Provision(r.Context(), profile, provRef); err != nil {
		s.store.Delete(rec.ID)
		s.logger.Error("activation failed", "rf", rec.ID, "supi", profile.Supi, "err", err)
		writeJSON(w, http.StatusInternalServerError, tmfError{Code: "500", Reason: "southbound provisioning failed", Message: err.Error()})
		return
	}
	s.logger.Info("activated", "rf", rec.ID, "supi", profile.Supi, "provRef", provRef)
	s.emitter.Emit(r.Context(), "ResourceFunctionCreateEvent", s.render(rec))
	writeJSON(w, http.StatusCreated, s.render(rec))
}

func (s *Server) listRF(w http.ResponseWriter, _ *http.Request) {
	recs := s.store.List()
	out := make([]resourceFunction, 0, len(recs))
	for _, rec := range recs {
		out = append(out, s.render(rec))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getRF(w http.ResponseWriter, r *http.Request) {
	rec := s.store.Get(chi.URLParam(r, "id"))
	if rec == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "resourceFunction not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.render(rec))
}

// patchRF replaces the characteristic set and re-provisions — the
// UPSERT semantics of the south side make this a converging operation.
func (s *Server) patchRF(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if s.store.Get(id) == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "resourceFunction not found"})
		return
	}
	var in resourceFunction
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "malformed patch", Message: err.Error()})
		return
	}
	if len(in.Characteristics) == 0 {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "patch must carry resourceCharacteristic"})
		return
	}
	profile, err := ProfileFromCharacteristics(in.Characteristics)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, tmfError{Code: "400", Reason: "invalid resourceCharacteristic set", Message: err.Error()})
		return
	}
	provRef := r.Header.Get(s.cfg.ProvenanceHeader)
	if err := s.south.Provision(r.Context(), profile, provRef); err != nil {
		s.logger.Error("re-activation failed", "rf", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, tmfError{Code: "500", Reason: "southbound provisioning failed", Message: err.Error()})
		return
	}
	rec := s.store.Update(id, redactAuth(in.Characteristics), profile)
	s.emitter.Emit(r.Context(), "ResourceFunctionAttributeValueChangeEvent", s.render(rec))
	writeJSON(w, http.StatusOK, s.render(rec))
}

// deleteRF removes the activation record. Phase-1 honesty: the lean
// Nudr codec profile has no subscription-data DELETE operations yet, so
// UDR-side data is retained until the codecs grow them — the record
// removal stops reconciliation and further mutation.
func (s *Server) deleteRF(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec := s.store.Get(id)
	if rec == nil {
		writeJSON(w, http.StatusNotFound, tmfError{Code: "404", Reason: "resourceFunction not found"})
		return
	}
	s.store.Delete(id)
	s.logger.Warn("deactivated locally; UDR data retained pending codec DELETE ops",
		"rf", id, "supi", rec.Profile.Supi)
	s.emitter.Emit(r.Context(), "ResourceFunctionDeleteEvent", s.render(rec))
	w.WriteHeader(http.StatusNoContent)
}

// redactAuth replaces the auth characteristic's value with a marker
// before it enters the store: RF reads echo characteristics back, and
// long-term key material must be write-only through this API (the UDR
// row is the only holder; sid-to-nrm.md §6).
func redactAuth(chars []Characteristic) []Characteristic {
	out := make([]Characteristic, len(chars))
	copy(out, chars)
	for i, c := range out {
		if c.Name != chAuth {
			continue
		}
		var a authValue
		method := "?"
		if err := json.Unmarshal(c.Value, &a); err == nil && a.Method != "" {
			method = a.Method
		}
		redacted, _ := json.Marshal(map[string]any{
			"authenticationMethod": method,
			"provisioned":          true,
			"k":                    "***REDACTED***",
		})
		out[i] = Characteristic{Name: chAuth, Value: redacted}
	}
	return out
}

func (s *Server) render(rec *Record) resourceFunction {
	return resourceFunction{
		ID:                  rec.ID,
		Href:                strings.TrimRight(s.cfg.BasePath, "/") + "/resourceFunction/" + rec.ID,
		Name:                rec.Name,
		AdministrativeState: "unlocked",
		OperationalState:    "enable",
		Characteristics:     rec.Characteristics,
		Type:                "ResourceFunction",
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil && !errors.Is(err, http.ErrHandlerTimeout) {
		slog.Default().Error("response encode failed", "err", err)
	}
}
