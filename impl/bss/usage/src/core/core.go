// Package core is the TMF635 usage service: it subscribes to the spine
// for the UsageEvents charging-mediation emits, stores rated usage
// records, and serves TMF635 queries plus per-subscriber rollups — the
// consumer the charging online leg was emitting into the void for.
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

// Usage is one rated usage record (TMF635 flavour).
type Usage struct {
	ID          string    `json:"id"`
	Supi        string    `json:"supi"`
	Volume      int64     `json:"usedVolume"`
	ChargingRef string    `json:"chargingDataRef,omitempty"`
	Final       bool      `json:"final,omitempty"`
	RatedAt     time.Time `json:"ratedAt"`
}

// Config for the service.
type Config struct {
	BasePath    string // e.g. /tmf-api/usageManagement/v4
	SpineURL    string // TMF688 base for the hub subscription
	CallbackURL string // how the spine reaches us
	Logger      *slog.Logger
}

// Service stores and serves usage.
type Service struct {
	cfg    Config
	cli    *http.Client
	logger *slog.Logger

	mu      sync.RWMutex
	records []Usage
}

// New builds the service.
func New(cfg Config) *Service {
	if cfg.BasePath == "" {
		cfg.BasePath = "/tmf-api/usageManagement/v4"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{cfg: cfg, cli: &http.Client{Timeout: 5 * time.Second}, logger: logger}
}

// Subscribe registers on the spine for UsageEvents (bounded retry).
func (s *Service) Subscribe(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"callback": s.cfg.CallbackURL, "query": "eventType=Usage"})
	deadline := time.Now().Add(60 * time.Second)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.SpineURL+"/hub", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.cli.Do(req)
		if err == nil && resp.StatusCode == http.StatusCreated {
			_ = resp.Body.Close()
			s.logger.Info("subscribed to spine for UsageEvents")
			return nil
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("usage: spine subscription failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Router: the spine callback plus the TMF635 read side.
func (s *Service) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Post("/callback", s.callback)
	base := strings.TrimRight(s.cfg.BasePath, "/")
	r.Route(base, func(r chi.Router) {
		r.Get("/usage", s.list)
		r.Get("/usageRollup/{supi}", s.rollup)
	})
	return r
}

func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	var ev struct {
		EventType string `json:"eventType"`
		Event     struct {
			Supi       string    `json:"supi"`
			UsedVolume int64     `json:"usedVolume"`
			Ref        string    `json:"chargingDataRef"`
			Final      bool      `json:"final"`
			RatedAt    time.Time `json:"ratedAt"`
		} `json:"event"`
	}
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if !strings.HasPrefix(ev.EventType, "Usage") || ev.Event.Supi == "" {
		return
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	u := Usage{ID: "usage-" + hex.EncodeToString(b), Supi: ev.Event.Supi,
		Volume: ev.Event.UsedVolume, ChargingRef: ev.Event.Ref, Final: ev.Event.Final,
		RatedAt: ev.Event.RatedAt}
	if u.RatedAt.IsZero() {
		u.RatedAt = time.Now().UTC()
	}
	s.mu.Lock()
	s.records = append(s.records, u)
	s.mu.Unlock()
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	supi := r.URL.Query().Get("supi")
	s.mu.RLock()
	out := []Usage{}
	for _, u := range s.records {
		if supi != "" && u.Supi != supi {
			continue
		}
		out = append(out, u)
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

// rollup is the TMF677-shaped aggregate the bill rides on.
func (s *Service) rollup(w http.ResponseWriter, r *http.Request) {
	supi := chi.URLParam(r, "supi")
	var total int64
	count := 0
	s.mu.RLock()
	for _, u := range s.records {
		if u.Supi == supi {
			total += u.Volume
			count++
		}
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"supi": supi, "totalVolume": total, "records": count})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
