package sim

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// Server is the eSIM-lite HTTP surface (SGP.22-shaped, simplified).
type Server struct {
	store  *Store
	gw     *Gateway
	logger *slog.Logger
}

func NewServer(store *Store, gw *Gateway, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{store: store, gw: gw, logger: logger}
}

// Router wires the routes (Go 1.22 method+path patterns).
func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /api/esim/profiles", s.create)
	mux.HandleFunc("GET /api/esim/profiles", s.list)
	mux.HandleFunc("GET /api/esim/profiles/{iccid}", s.get)
	mux.HandleFunc("DELETE /api/esim/profiles/{iccid}", s.del)
	mux.HandleFunc("GET /api/esim/profiles/{iccid}/usim", s.usim)
	mux.HandleFunc("POST /api/esim/profiles/{iccid}/state", s.setState)
	mux.HandleFunc("POST /api/esim/profiles/{iccid}/provision", s.provision)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var p Profile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		errJSON(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	if err := p.Validate(); err != nil {
		errJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	saved := s.store.Put(p)
	s.logger.Info("sim profile provisioned", "iccid", saved.ICCID, "imsi", saved.IMSI,
		"ri", saved.RoutingIndicator, "scheme", saved.ProtectionScheme)
	// Integrate with the UDR: push the credentials as an
	// AuthenticationSubscription. Best-effort — a gateway hiccup must not
	// fail the SIM personalization; the outcome is recorded on the profile
	// and retryable via POST .../provision.
	if s.gw.Enabled() {
		saved = s.pushToUDR(r.Context(), saved.ICCID)
	}
	writeJSON(w, http.StatusCreated, saved.Redacted())
}

// pushToUDR sends the profile's credentials to the UDR (via the gateway)
// and records the outcome on the stored profile, returning the updated
// record. On any failure the profile keeps udrProvisioned=false with the
// error attached so the operator can retry.
func (s *Server) pushToUDR(ctx context.Context, iccid string) Profile {
	p, ok := s.store.Get(iccid)
	if !ok {
		return Profile{}
	}
	if err := s.gw.ProvisionAuth(ctx, p); err != nil {
		s.logger.Warn("udr credential push failed", "iccid", iccid, "supi", p.Supi(), "err", err)
		if updated, found := s.store.SetUdr(iccid, false, err.Error()); found {
			return updated
		}
		return p
	}
	s.logger.Info("udr credentials provisioned", "iccid", iccid, "supi", p.Supi(), "plmn", p.Plmn())
	if updated, found := s.store.SetUdr(iccid, true, ""); found {
		return updated
	}
	return p
}

// provision (re-)pushes an existing profile's credentials to the UDR — the
// retry path for a create that could not reach the gateway.
func (s *Server) provision(w http.ResponseWriter, r *http.Request) {
	iccid := r.PathValue("iccid")
	if _, ok := s.store.Get(iccid); !ok {
		errJSON(w, http.StatusNotFound, "profile not found")
		return
	}
	if !s.gw.Enabled() {
		errJSON(w, http.StatusServiceUnavailable, "provisioning-gateway not configured")
		return
	}
	updated := s.pushToUDR(r.Context(), iccid)
	if !updated.UdrProvisioned {
		errJSON(w, http.StatusBadGateway, "udr push failed: "+updated.UdrError)
		return
	}
	writeJSON(w, http.StatusOK, updated.Redacted())
}

func (s *Server) list(w http.ResponseWriter, _ *http.Request) {
	out := s.store.List()
	red := make([]Profile, len(out))
	for i, p := range out {
		red[i] = p.Redacted()
	}
	writeJSON(w, http.StatusOK, red)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	p, ok := s.store.Get(r.PathValue("iccid"))
	if !ok {
		errJSON(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, p.Redacted())
}

func (s *Server) del(w http.ResponseWriter, r *http.Request) {
	if !s.store.Delete(r.PathValue("iccid")) {
		errJSON(w, http.StatusNotFound, "profile not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// usim returns the full USIM personalization blob — the SIM-vendor / eUICC
// feed. Unlike the list/get echoes this carries the real K/OPc, so it is
// the one endpoint that hands out the long-term secrets (by design).
func (s *Server) usim(w http.ResponseWriter, r *http.Request) {
	p, ok := s.store.Get(r.PathValue("iccid"))
	if !ok {
		errJSON(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, p.USIMProfile())
}

func (s *Server) setState(w http.ResponseWriter, r *http.Request) {
	var body struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		errJSON(w, http.StatusBadRequest, "malformed JSON body")
		return
	}
	p, err := s.store.SetState(r.PathValue("iccid"), body.State)
	if err != nil {
		code := http.StatusBadRequest
		if err.Error() == "not found" {
			code = http.StatusNotFound
		}
		errJSON(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p.Redacted())
}
