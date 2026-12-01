// Package core is the NWDAF consumer (TS 29.520): it subscribes to
// Nnwdaf_EventsSubscription with a callback and republishes every
// notification on the TMF688 spine as NwdafAnalyticsEvent — network
// analytics become studio events, one spine, no side channels.
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Config for the client.
type Config struct {
	NwdafURL    string   // Nnwdaf_EventsSubscription base, e.g. http://nwdaf:8080/nnwdaf-eventssubscription/v1
	EventIDs    []string // e.g. NF_LOAD, SERVICE_EXPERIENCE (TS 29.520 NwdafEvent)
	CallbackURL string   // how NWDAF reaches us
	Logger      *slog.Logger
}

// Client bridges NWDAF to the spine.
type Client struct {
	cfg      Config
	emitter  *events.Emitter
	cli      *http.Client
	logger   *slog.Logger
	received atomic.Int64
}

// New builds the bridge.
func New(cfg Config, emitter *events.Emitter) *Client {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if len(cfg.EventIDs) == 0 {
		cfg.EventIDs = []string{"NF_LOAD"}
	}
	return &Client{cfg: cfg, emitter: emitter, cli: &http.Client{Timeout: 5 * time.Second}, logger: logger}
}

// Subscribe registers with the NWDAF (TS 29.520 subscription shape),
// retried with a bounded deadline.
func (c *Client) Subscribe(ctx context.Context) error {
	subs := make([]map[string]interface{}, 0, len(c.cfg.EventIDs))
	for _, id := range c.cfg.EventIDs {
		subs = append(subs, map[string]interface{}{"event": map[string]string{"event": id}})
	}
	body, _ := json.Marshal(map[string]interface{}{
		"eventSubscriptions": subs,
		"notificationURI":    c.cfg.CallbackURL,
	})
	deadline := time.Now().Add(60 * time.Second)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.NwdafURL+"/subscriptions", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.cli.Do(req)
		if err == nil && resp.StatusCode == http.StatusCreated {
			_ = resp.Body.Close()
			c.logger.Info("subscribed to NWDAF", "events", c.cfg.EventIDs)
			return nil
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("nwdaf-client: subscription failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Handler receives Nnwdaf notifications and republishes them.
func (c *Client) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/notify", func(w http.ResponseWriter, r *http.Request) {
		var notif struct {
			EventNotifications []json.RawMessage `json:"eventNotifications"`
		}
		if err := json.NewDecoder(r.Body).Decode(&notif); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		for _, n := range notif.EventNotifications {
			c.received.Add(1)
			var probe struct {
				Event string `json:"event"`
			}
			_ = json.Unmarshal(n, &probe)
			c.emitter.Emit(r.Context(), "NwdafAnalyticsEvent."+probe.Event, n)
		}
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int64{"received": c.received.Load()})
	})
	return mux
}
