// Package nchf is the online charging leg: the Nchf_ConvergedCharging
// server (TS 32.291 §6.2 shape) the CHF/SMF talks to, mediating quota
// against TMF654 buckets and emitting rated usage as TMF688 events
// (TMF635 usage records ride the spine until the usage component
// lands). Offline CDR-file mediation is the deliberately-absent second
// leg — see the component README.
package nchf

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

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/charging-mediation/src/balance"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// session is one charging data session.
type session struct {
	Ref      string
	Supi     string
	Reserved int64
	// IMS session context (TS 32.291 IMSChargingInformation subset)
	// captured at create so the release-side usage record carries
	// the call identity even when the release body omits it.
	IMS       *imsChargingInfo
	StartedAt time.Time
}

// Config for the server.
type Config struct {
	BasePath     string // e.g. /nchf-convergedcharging/v3
	DefaultQuota int64  // bytes granted per request
	// DefaultQuotaSeconds is the time-unit grant for voice/IMS
	// sessions (multipleUnitUsage requestedUnit.time). Rating of
	// voice time against TMF620 productOfferingPrice is the declared
	// follow-up (README) — Phase-2 grants time without decrementing
	// the volume bucket and emits fully-attributed usage records.
	DefaultQuotaSeconds uint32
	Logger              *slog.Logger
}

// Server mediates online charging.
type Server struct {
	cfg     Config
	store   *balance.Store
	emitter *events.Emitter
	logger  *slog.Logger

	mu       sync.Mutex
	sessions map[string]*session
}

// NewServer wires the mediator.
func NewServer(cfg Config, store *balance.Store, emitter *events.Emitter) *Server {
	if cfg.BasePath == "" {
		cfg.BasePath = "/nchf-convergedcharging/v3"
	}
	if cfg.DefaultQuota <= 0 {
		cfg.DefaultQuota = 10 << 20 // 10 MiB per grant
	}
	if cfg.DefaultQuotaSeconds == 0 {
		cfg.DefaultQuotaSeconds = 300 // 5 min per voice grant
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{cfg: cfg, store: store, emitter: emitter, logger: logger, sessions: map[string]*session{}}
}

// TS 32.291 unit containers — the standards-shaped leg the IMS core's
// CTF sends (vendored OAS: specs/3gpp/charging/openapi/
// TS32291_Nchf_ConvergedCharging.yaml). The pre-existing top-level
// usedUnit/requestedUnit legacy shape stays accepted unchanged.
type requestedUnit struct {
	Time                 uint32 `json:"time,omitempty"`
	TotalVolume          int64  `json:"totalVolume,omitempty"`
	ServiceSpecificUnits int64  `json:"serviceSpecificUnits,omitempty"`
}

type usedUnitContainer struct {
	Time                 uint32 `json:"time,omitempty"`
	TotalVolume          int64  `json:"totalVolume,omitempty"`
	ServiceSpecificUnits int64  `json:"serviceSpecificUnits,omitempty"`
	TriggerTimestamp     string `json:"triggerTimestamp,omitempty"`
}

type multipleUnitUsage struct {
	RatingGroup       int32               `json:"ratingGroup"`
	RequestedUnit     *requestedUnit      `json:"requestedUnit,omitempty"`
	UsedUnitContainer []usedUnitContainer `json:"usedUnitContainer,omitempty"`
}

// imsChargingInfo is the TS 32.291 IMSChargingInformation subset the
// usage pipeline attributes voice records with.
type imsChargingInfo struct {
	IMSNodeFunctionality  string   `json:"iMSNodeFunctionality,omitempty"`
	RoleOfNode            string   `json:"roleOfNode,omitempty"`
	UserSessionID         string   `json:"userSessionID,omitempty"`
	CallingPartyAddresses []string `json:"callingPartyAddresses,omitempty"`
	CalledPartyAddress    string   `json:"calledPartyAddress,omitempty"`
	ImsChargingIdentifier string   `json:"imsChargingIdentifier,omitempty"`
}

type chargingRequest struct {
	SubscriberIdentifier string `json:"subscriberIdentifier"` // SUPI or IMPU
	// usedUnit reports consumption since the last grant (update only).
	UsedUnit struct {
		TotalVolume int64 `json:"totalVolume"`
	} `json:"usedUnit,omitempty"`
	// requestedUnit asks for the next grant; zero = DefaultQuota.
	RequestedUnit struct {
		TotalVolume int64 `json:"totalVolume"`
	} `json:"requestedUnit,omitempty"`
	// TS 32.291-shaped containers (IMS CTF leg).
	MultipleUnitUsage []multipleUnitUsage `json:"multipleUnitUsage,omitempty"`
	IMS               *imsChargingInfo    `json:"iMSChargingInformation,omitempty"`
}

// usedSeconds sums the time units across the containers.
func (r *chargingRequest) usedSeconds() uint32 {
	var total uint32
	for _, m := range r.MultipleUnitUsage {
		for _, u := range m.UsedUnitContainer {
			total += u.Time
		}
	}
	return total
}

// wantsTime reports whether the request is on the time-unit (voice)
// path: an IMS info block or a time-unit request marks it.
func (r *chargingRequest) wantsTime() bool {
	if r.IMS != nil {
		return true
	}
	for _, m := range r.MultipleUnitUsage {
		if m.RequestedUnit != nil && m.RequestedUnit.Time > 0 {
			return true
		}
		for _, u := range m.UsedUnitContainer {
			if u.Time > 0 {
				return true
			}
		}
	}
	return false
}

type chargingResponse struct {
	InvocationRef string `json:"invocationSequenceNumber,omitempty"`
	// totalVolume stays unconditionally serialized — the legacy
	// volume consumers read a literal 0 on exhausted grants; only
	// the (new) time field is omitted when absent.
	GrantedUnit struct {
		TotalVolume int64  `json:"totalVolume"`
		Time        uint32 `json:"time,omitempty"`
	} `json:"grantedUnit"`
	FinalUnitIndication bool `json:"finalUnitIndication,omitempty"`
}

type nchfError struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Router builds the chi router (plus the TMF654 top-up side door the
// portal/BSS uses until prepay-balance is its own component).
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Post("/chargingdata", s.create)
		r.Post("/chargingdata/{ref}/update", s.update)
		r.Post("/chargingdata/{ref}/release", s.release)
	})
	r.Post("/tmf-api/prepayBalanceManagement/v4/topup", s.topUp)
	r.Get("/tmf-api/prepayBalanceManagement/v4/bucket/{supi}", s.bucket)
	return r
}

// create opens a charging session with an initial grant.
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var in chargingRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SubscriberIdentifier == "" {
		writeJSON(w, http.StatusBadRequest, nchfError{Title: "subscriberIdentifier required", Status: 400})
		return
	}

	// Voice/IMS (time-unit) path: grant time without touching the
	// volume bucket — voice rating against the product catalog is
	// the declared follow-up (Config.DefaultQuotaSeconds note).
	if in.wantsTime() {
		ref := newRef()
		s.mu.Lock()
		s.sessions[ref] = &session{Ref: ref, Supi: in.SubscriberIdentifier,
			IMS: in.IMS, StartedAt: time.Now()}
		s.mu.Unlock()
		s.logger.Info("voice charging session opened", "ref", ref,
			"icid", imsIcid(in.IMS), "role", imsRole(in.IMS))
		w.Header().Set("Location", strings.TrimRight(s.cfg.BasePath, "/")+"/chargingdata/"+ref)
		out := chargingResponse{}
		out.GrantedUnit.Time = s.cfg.DefaultQuotaSeconds
		writeJSON(w, http.StatusCreated, out)
		return
	}

	granted, final, err := s.reserve(in.SubscriberIdentifier, in.RequestedUnit.TotalVolume)
	if err != nil {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "no balance bucket", Status: 404, Detail: err.Error()})
		return
	}
	if granted == 0 {
		writeJSON(w, http.StatusForbidden, nchfError{Title: "QUOTA_LIMIT_REACHED", Status: 403})
		return
	}
	ref := newRef()
	s.mu.Lock()
	s.sessions[ref] = &session{Ref: ref, Supi: in.SubscriberIdentifier, Reserved: granted}
	s.mu.Unlock()

	w.Header().Set("Location", strings.TrimRight(s.cfg.BasePath, "/")+"/chargingdata/"+ref)
	out := chargingResponse{FinalUnitIndication: final}
	out.GrantedUnit.TotalVolume = granted
	writeJSON(w, http.StatusCreated, out)
}

func newRef() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "cd-" + hex.EncodeToString(b)
}

func imsIcid(i *imsChargingInfo) string {
	if i == nil {
		return ""
	}
	return i.ImsChargingIdentifier
}

func imsRole(i *imsChargingInfo) string {
	if i == nil {
		return ""
	}
	return i.RoleOfNode
}

// update settles used units and grants the next quota.
func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	s.mu.Lock()
	sess, ok := s.sessions[ref]
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "charging data ref not found", Status: 404})
		return
	}
	var in chargingRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, nchfError{Title: "malformed charging request", Status: 400})
		return
	}

	// Voice/IMS interim report: emit the usage, grant more time.
	if sess.IMS != nil || in.wantsTime() {
		if secs := in.usedSeconds(); secs > 0 {
			s.emitter.Emit(r.Context(), "UsageEvent", voiceUsage(sess, ref, secs, false))
		}
		out := chargingResponse{}
		out.GrantedUnit.Time = s.cfg.DefaultQuotaSeconds
		writeJSON(w, http.StatusOK, out)
		return
	}

	if err := s.store.Consume(sess.Supi, sess.Reserved, in.UsedUnit.TotalVolume); err != nil {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "no balance bucket", Status: 404})
		return
	}
	// Rated usage onto the spine (TMF635-shaped payload).
	s.emitter.Emit(r.Context(), "UsageEvent", map[string]interface{}{
		"supi": sess.Supi, "chargingDataRef": ref,
		"usedVolume": in.UsedUnit.TotalVolume, "ratedAt": time.Now().UTC(),
	})

	granted, final, err := s.reserve(sess.Supi, in.RequestedUnit.TotalVolume)
	if err != nil {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "no balance bucket", Status: 404})
		return
	}
	s.mu.Lock()
	sess.Reserved = granted
	s.mu.Unlock()
	if granted == 0 {
		s.emitter.Emit(r.Context(), "QuotaExhaustedEvent", map[string]string{"supi": sess.Supi, "chargingDataRef": ref})
	}
	out := chargingResponse{FinalUnitIndication: final || granted == 0}
	out.GrantedUnit.TotalVolume = granted
	writeJSON(w, http.StatusOK, out)
}

// release closes the session, settling any final usage.
func (s *Server) release(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	s.mu.Lock()
	sess, ok := s.sessions[ref]
	delete(s.sessions, ref)
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "charging data ref not found", Status: 404})
		return
	}
	var in chargingRequest
	_ = json.NewDecoder(r.Body).Decode(&in)

	// Voice/IMS final report: one fully-attributed usage record —
	// this is the row the CDR/billing views build from.
	if sess.IMS != nil || in.wantsTime() {
		if in.IMS != nil && sess.IMS == nil {
			sess.IMS = in.IMS // release-only attribution
		}
		s.emitter.Emit(r.Context(), "UsageEvent", voiceUsage(sess, ref, in.usedSeconds(), true))
		s.logger.Info("voice charging session released", "ref", ref,
			"seconds", in.usedSeconds(), "icid", imsIcid(sess.IMS))
		w.WriteHeader(http.StatusNoContent)
		return
	}

	_ = s.store.Consume(sess.Supi, sess.Reserved, in.UsedUnit.TotalVolume)
	if in.UsedUnit.TotalVolume > 0 {
		s.emitter.Emit(r.Context(), "UsageEvent", map[string]interface{}{
			"supi": sess.Supi, "chargingDataRef": ref,
			"usedVolume": in.UsedUnit.TotalVolume, "ratedAt": time.Now().UTC(), "final": true,
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

// voiceUsage is the TMF635-shaped voice usage record put on the
// TMF688 spine: identity from the session's IMSChargingInformation,
// quantity in seconds. The portal's CDR view and the usage component
// consume these (replacing the mocked voice CDRs).
func voiceUsage(sess *session, ref string, seconds uint32, final bool) map[string]interface{} {
	out := map[string]interface{}{
		"supi":            sess.Supi,
		"chargingDataRef": ref,
		"usedSeconds":     seconds,
		"serviceType":     "voice",
		"ratedAt":         time.Now().UTC(),
		"final":           final,
	}
	if sess.IMS != nil {
		out["icid"] = sess.IMS.ImsChargingIdentifier
		out["roleOfNode"] = sess.IMS.RoleOfNode
		out["callId"] = sess.IMS.UserSessionID
		out["calledParty"] = sess.IMS.CalledPartyAddress
		if len(sess.IMS.CallingPartyAddresses) > 0 {
			out["callingParty"] = sess.IMS.CallingPartyAddresses[0]
		}
		out["nodeFunctionality"] = sess.IMS.IMSNodeFunctionality
	}
	if !sess.StartedAt.IsZero() {
		out["startedAt"] = sess.StartedAt.UTC()
	}
	return out
}

func (s *Server) reserve(supi string, requested int64) (int64, bool, error) {
	if requested <= 0 {
		requested = s.cfg.DefaultQuota
	}
	return s.store.Reserve(supi, requested)
}

func (s *Server) topUp(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Supi   string `json:"supi"`
		Volume int64  `json:"volume"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Supi == "" || in.Volume <= 0 {
		writeJSON(w, http.StatusBadRequest, nchfError{Title: "supi and positive volume required", Status: 400})
		return
	}
	b := s.store.TopUp(in.Supi, in.Volume)
	s.emitter.Emit(r.Context(), "BalanceTopUpEvent", b)
	writeJSON(w, http.StatusCreated, b)
}

func (s *Server) bucket(w http.ResponseWriter, r *http.Request) {
	b := s.store.Get(chi.URLParam(r, "supi"))
	if b == nil {
		writeJSON(w, http.StatusNotFound, nchfError{Title: "bucket not found", Status: 404})
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
