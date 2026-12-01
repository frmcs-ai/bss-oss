// Package loop is the assurance closed loop (ZSM 009-2 SLS-assurance
// pattern, declared in ../../closed-loop/loop-def.yaml): it subscribes
// to the TMF688 spine, correlates what arrives, and decides within its
// authority — Phase-1 authority is L2 (assisted): classify and raise
// TMF724 incidents with evidence; automated MnS remediation is the next
// authority step and is deliberately absent, not implied.
package loop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Rule maps an event family to an incident.
type Rule struct {
	EventTypePrefix string `yaml:"eventTypePrefix" json:"eventTypePrefix"`
	// MinSeverity applies to AlarmEvents ("" = any).
	MinSeverity string `yaml:"minSeverity" json:"minSeverity,omitempty"`
	// IncidentSeverity for the raised incident.
	IncidentSeverity string `yaml:"incidentSeverity" json:"incidentSeverity"`
	Category         string `yaml:"category" json:"category"`
}

// DefaultRules cover the studio's known failure signals.
func DefaultRules() []Rule {
	return []Rule{
		{EventTypePrefix: "AlarmEvent", MinSeverity: "MAJOR", IncidentSeverity: "major", Category: "alarm"},
		{EventTypePrefix: "ProvisioningDriftEvent", IncidentSeverity: "major", Category: "drift"},
		{EventTypePrefix: "IntentEscalationEvent", IncidentSeverity: "major", Category: "intent-escalation"},
		{EventTypePrefix: "SubscriptionSuspendedEvent", IncidentSeverity: "minor", Category: "spine"},
	}
}

var severityRank = map[string]int{"CLEARED": 0, "INDETERMINATE": 1, "WARNING": 2, "MINOR": 3, "MAJOR": 4, "CRITICAL": 5}

// Config for the runtime.
type Config struct {
	SpineURL    string // TMF688 base, e.g. http://event-management:8080/tmf-api/event/v4
	IncidentURL string // TMF724 base, e.g. http://incident-management:8080/tmf-api/incidentManagement/v4
	ListenAddr  string // where our hub callback listens, e.g. 0.0.0.0:8080
	CallbackURL string // how the spine reaches us, e.g. http://closed-loop-runtime:8080/callback
	Rules       []Rule
	Logger      *slog.Logger
}

// Runtime is the loop.
type Runtime struct {
	cfg    Config
	cli    *http.Client
	logger *slog.Logger

	mu      sync.Mutex
	handled int
	raised  int
}

// New builds the runtime.
func New(cfg Config) *Runtime {
	if len(cfg.Rules) == 0 {
		cfg.Rules = DefaultRules()
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Runtime{cfg: cfg, cli: &http.Client{Timeout: 5 * time.Second}, logger: logger}
}

// Handler is the hub-callback endpoint the spine posts events to.
func (rt *Runtime) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			EventID   string          `json:"eventId"`
			EventType string          `json:"eventType"`
			Source    string          `json:"source"`
			Event     json.RawMessage `json:"event"`
		}
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		go rt.handle(e.EventID, e.EventType, e.Source, e.Event)
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"handled": rt.handled, "raised": rt.raised})
	})
	return mux
}

// Subscribe registers the loop on the spine (retried until it lands —
// the loop can start before the spine).
func (rt *Runtime) Subscribe(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"callback": rt.cfg.CallbackURL})
	deadline := time.Now().Add(60 * time.Second)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rt.cfg.SpineURL+"/hub", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := rt.cli.Do(req)
		if err == nil && resp.StatusCode == http.StatusCreated {
			_ = resp.Body.Close()
			rt.logger.Info("subscribed to spine", "callback", rt.cfg.CallbackURL)
			return nil
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("loop: spine subscription failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// handle is monitor→analyze→decide→act for one event.
func (rt *Runtime) handle(eventID, eventType, source string, payload json.RawMessage) {
	rt.mu.Lock()
	rt.handled++
	rt.mu.Unlock()

	rule := rt.match(eventType, payload)
	if rule == nil {
		return
	}
	// Act (L2): raise the incident with the event as evidence. sourceRef
	// dedup lives in incident-management — re-fired loops don't re-ticket.
	inc := map[string]interface{}{
		"severity":  rule.IncidentSeverity,
		"category":  rule.Category,
		"name":      eventType + " from " + source,
		"sourceRef": sourceRef(eventType, payload, eventID),
		"evidence":  payload,
	}
	raw, _ := json.Marshal(inc)
	resp, err := rt.cli.Post(rt.cfg.IncidentURL+"/incident", "application/json", bytes.NewReader(raw))
	if err != nil {
		rt.logger.Error("incident raise failed", "eventType", eventType, "err", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusCreated {
		rt.mu.Lock()
		rt.raised++
		rt.mu.Unlock()
		rt.logger.Warn("incident raised from spine event", "eventType", eventType, "source", source)
	}
}

// match analyzes an event against the rules.
func (rt *Runtime) match(eventType string, payload json.RawMessage) *Rule {
	for i := range rt.cfg.Rules {
		r := &rt.cfg.Rules[i]
		if !strings.HasPrefix(eventType, r.EventTypePrefix) {
			continue
		}
		if r.MinSeverity != "" {
			var a struct {
				PerceivedSeverity string `json:"perceivedSeverity"`
			}
			_ = json.Unmarshal(payload, &a)
			if severityRank[a.PerceivedSeverity] < severityRank[r.MinSeverity] {
				return nil
			}
		}
		return r
	}
	return nil
}

// sourceRef extracts the strongest correlation key the payload offers.
func sourceRef(eventType string, payload json.RawMessage, fallback string) string {
	var probe struct {
		AlarmID  string `json:"alarmId"`
		IntentID string `json:"intentId"`
		RF       string `json:"resourceFunctionId"`
	}
	_ = json.Unmarshal(payload, &probe)
	switch {
	case probe.AlarmID != "":
		return probe.AlarmID
	case probe.IntentID != "":
		return probe.IntentID
	case probe.RF != "":
		return probe.RF
	}
	return eventType + "/" + fallback
}
