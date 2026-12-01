// Package core is the CAMARA exposure gateway: the developer-facing
// QualityOnDemand API (specs/camara/quality-on-demand) served
// northbound, fulfilled by creating TMF921 networkKpi intents on
// intent-oss — a QoD session *is* a latency intent with a lifetime.
// QoS profiles map to intent targets in config; the developer never
// sees TMF or 3GPP.
package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// Profile maps a CAMARA qosProfile to an intent target.
type Profile struct {
	Name         string  `yaml:"name" json:"name"`                 // e.g. QOS_E (CAMARA)
	MaxLatencyMs float64 `yaml:"maxLatencyMs" json:"maxLatencyMs"` // intent target (lte)
	PromQL       string  `yaml:"promql" json:"promql"`             // fulfilment evidence query
	Sst          int     `yaml:"sst" json:"sst"`
	Sd           string  `yaml:"sd" json:"sd"`
	Dnn          string  `yaml:"dnn" json:"dnn"`
}

// Session is one QoD session.
type Session struct {
	ID         string    `json:"sessionId"`
	Device     string    `json:"device"` // phone number / IP per CAMARA; opaque here
	QosProfile string    `json:"qosProfile"`
	Status     string    `json:"qosStatus"` // REQUESTED | AVAILABLE | UNAVAILABLE
	IntentRef  string    `json:"-"`
	Created    time.Time `json:"startedAt"`
}

// Config for the gateway.
type Config struct {
	BasePath  string // e.g. /quality-on-demand/v0
	IntentURL string // TMF921 base on intent-oss
	Profiles  []Profile
	Logger    *slog.Logger
}

// Gateway bridges CAMARA to intents.
type Gateway struct {
	cfg    Config
	cli    *http.Client
	logger *slog.Logger

	mu       sync.RWMutex
	sessions map[string]*Session
}

// New builds the gateway.
func New(cfg Config) *Gateway {
	if cfg.BasePath == "" {
		cfg.BasePath = "/quality-on-demand/v0"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Gateway{cfg: cfg, cli: &http.Client{Timeout: 10 * time.Second},
		logger: logger, sessions: map[string]*Session{}}
}

type camaraError struct {
	Status  int    `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Router builds the chi router (CAMARA QoD surface).
func (g *Gateway) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	base := strings.TrimRight(g.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Post("/sessions", g.createSession)
		r.Get("/sessions/{id}", g.getSession)
		r.Delete("/sessions/{id}", g.deleteSession)
	})
	return r
}

func (g *Gateway) profile(name string) *Profile {
	for i := range g.cfg.Profiles {
		if g.cfg.Profiles[i].Name == name {
			return &g.cfg.Profiles[i]
		}
	}
	return nil
}

func (g *Gateway) createSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Device     string `json:"device"`
		QosProfile string `json:"qosProfile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Device == "" || in.QosProfile == "" {
		writeJSON(w, http.StatusBadRequest, camaraError{Status: 400, Code: "INVALID_ARGUMENT", Message: "device and qosProfile required"})
		return
	}
	p := g.profile(in.QosProfile)
	if p == nil {
		writeJSON(w, http.StatusBadRequest, camaraError{Status: 400, Code: "QOS_PROFILE_UNKNOWN", Message: "unknown qosProfile " + in.QosProfile})
		return
	}
	intentID, err := g.createIntent(r.Context(), in.Device, p)
	if err != nil {
		g.logger.Error("intent creation failed", "device", in.Device, "err", err)
		writeJSON(w, http.StatusServiceUnavailable, camaraError{Status: 503, Code: "QOS_UNAVAILABLE", Message: "network intent could not be placed"})
		return
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	s := &Session{ID: "qod-" + hex.EncodeToString(b), Device: in.Device,
		QosProfile: in.QosProfile, Status: "AVAILABLE", IntentRef: intentID, Created: time.Now().UTC()}
	g.mu.Lock()
	g.sessions[s.ID] = s
	g.mu.Unlock()
	writeJSON(w, http.StatusCreated, s)
}

// createIntent places the TMF921 networkKpi intent behind the session.
func (g *Gateway) createIntent(ctx context.Context, device string, p *Profile) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"name": "qod/" + device + "/" + p.Name,
		"intentExpectation": []map[string]interface{}{{
			"id":              "qos",
			"expectationType": "networkKpi",
			"scope":           map[string]interface{}{"sst": p.Sst, "sd": p.Sd, "dnn": p.Dnn},
			"kpi":             "e2eLatency",
			"promql":          p.PromQL,
			"target":          map[string]interface{}{"operator": "lte", "value": p.MaxLatencyMs, "unit": "ms"},
		}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.IntentURL+"/intent", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.cli.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("intent status %d", resp.StatusCode)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.ID == "" {
		return "", fmt.Errorf("intent response missing id")
	}
	return out.ID, nil
}

// getSession reflects the backing intent's state onto CAMARA qosStatus.
func (g *Gateway) getSession(w http.ResponseWriter, r *http.Request) {
	g.mu.RLock()
	s, ok := g.sessions[chi.URLParam(r, "id")]
	g.mu.RUnlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, camaraError{Status: 404, Code: "NOT_FOUND", Message: "session not found"})
		return
	}
	cp := *s
	if st := g.intentState(r.Context(), s.IntentRef); st != "" {
		switch st {
		case "fulfilled", "inProgress":
			cp.Status = "AVAILABLE"
		case "degraded":
			cp.Status = "UNAVAILABLE"
		default:
			cp.Status = "REQUESTED"
		}
	}
	writeJSON(w, http.StatusOK, cp)
}

func (g *Gateway) intentState(ctx context.Context, id string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.cfg.IntentURL+"/intent/"+id, nil)
	if err != nil {
		return ""
	}
	resp, err := g.cli.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		State string `json:"state"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.State
}

// deleteSession removes the session and its backing intent.
func (g *Gateway) deleteSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	g.mu.Lock()
	s, ok := g.sessions[id]
	delete(g.sessions, id)
	g.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, camaraError{Status: 404, Code: "NOT_FOUND", Message: "session not found"})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, g.cfg.IntentURL+"/intent/"+s.IntentRef, nil)
	if err == nil {
		if resp, err := g.cli.Do(req); err == nil {
			_ = resp.Body.Close()
		} else {
			g.logger.Warn("backing intent removal failed", "session", id, "intent", s.IntentRef, "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
