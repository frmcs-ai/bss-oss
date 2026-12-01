// Package spine is the studio's single event fabric: TMF688 events in,
// filtered webhook fan-out with retry-then-park, and a bounded replay
// ring. Backpressure over loss: when the ring is saturated with events
// still inside the retention window, ingest refuses (429) instead of
// silently dropping — producers retry per TMF630.
package spine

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
)

// Event is the stored TMF688 envelope.
type Event struct {
	EventID   string          `json:"eventId"`
	EventTime time.Time       `json:"eventTime"`
	EventType string          `json:"eventType"`
	Source    string          `json:"source,omitempty"`
	Event     json.RawMessage `json:"event,omitempty"`
}

// ErrSaturated is returned when the ring is full of in-retention events.
var ErrSaturated = fmt.Errorf("spine: buffer saturated with in-retention events")

// Subscription is one hub listener.
type Subscription struct {
	ID       string `json:"id"`
	Callback string `json:"callback"`
	// EventTypePrefix filters delivery ("" = everything). Prefix match
	// keeps families addressable (e.g. "Alarm" or "Intent").
	EventTypePrefix string `json:"eventTypePrefix,omitempty"`
	Parked          bool   `json:"parked,omitempty"`
}

// Config for the spine.
type Config struct {
	MaxEvents         int
	Retention         time.Duration
	MaxSubscribers    int
	DeliveryTimeout   time.Duration
	DeliveryRetries   int
	ParkAfterFailures int
	Logger            *slog.Logger
}

// Spine is the fabric.
type Spine struct {
	cfg    Config
	logger *slog.Logger

	mu       sync.RWMutex
	ring     []Event
	subs     map[string]*Subscription
	failures map[string]int // consecutive delivery failures per sub
}

// New builds the spine.
func New(cfg Config) *Spine {
	if cfg.MaxEvents <= 0 {
		cfg.MaxEvents = 1000000
	}
	if cfg.Retention <= 0 {
		cfg.Retention = 72 * time.Hour
	}
	if cfg.MaxSubscribers <= 0 {
		cfg.MaxSubscribers = 128
	}
	if cfg.DeliveryTimeout <= 0 {
		cfg.DeliveryTimeout = 5 * time.Second
	}
	if cfg.DeliveryRetries <= 0 {
		cfg.DeliveryRetries = 5
	}
	if cfg.ParkAfterFailures <= 0 {
		cfg.ParkAfterFailures = 50
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Spine{cfg: cfg, logger: logger, subs: map[string]*Subscription{}, failures: map[string]int{}}
}

func newID(prefix string) string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// Publish stores the event and fans it out. Missing id/time are filled.
func (s *Spine) Publish(ctx context.Context, e Event) (Event, error) {
	if e.EventType == "" {
		return Event{}, fmt.Errorf("spine: eventType required")
	}
	if e.EventID == "" {
		e.EventID = newID("ev")
	}
	if e.EventTime.IsZero() {
		e.EventTime = time.Now().UTC()
	}

	s.mu.Lock()
	if len(s.ring) >= s.cfg.MaxEvents {
		// Evict only what has aged out of retention; otherwise refuse.
		if time.Since(s.ring[0].EventTime) < s.cfg.Retention {
			s.mu.Unlock()
			return Event{}, ErrSaturated
		}
		s.ring = s.ring[1:]
	}
	s.ring = append(s.ring, e)
	targets := make([]Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		if !sub.Parked && matches(sub, e) {
			targets = append(targets, *sub)
		}
	}
	s.mu.Unlock()

	for _, sub := range targets {
		go s.deliver(sub, e)
	}
	_ = ctx
	return e, nil
}

func matches(sub *Subscription, e Event) bool {
	return sub.EventTypePrefix == "" || strings.HasPrefix(e.EventType, sub.EventTypePrefix)
}

// deliver posts with bounded retries; consecutive failures past the
// budget park the subscription and announce it on the spine itself.
func (s *Spine) deliver(sub Subscription, e Event) {
	body, _ := json.Marshal(e)
	backoff := 200 * time.Millisecond
	for attempt := 0; attempt <= s.cfg.DeliveryRetries; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), s.cfg.DeliveryTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Callback, bytes.NewReader(body))
		if err != nil {
			cancel()
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		cancel()
		if err == nil && resp.StatusCode < 300 {
			_ = resp.Body.Close()
			s.mu.Lock()
			s.failures[sub.ID] = 0
			s.mu.Unlock()
			return
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		if attempt < s.cfg.DeliveryRetries {
			time.Sleep(backoff)
			backoff *= 2
		}
	}

	s.mu.Lock()
	s.failures[sub.ID]++
	fails := s.failures[sub.ID]
	parked := false
	if fails >= s.cfg.ParkAfterFailures {
		if real, ok := s.subs[sub.ID]; ok && !real.Parked {
			real.Parked = true
			parked = true
		}
	}
	s.mu.Unlock()

	s.logger.Warn("delivery failed", "subscription", sub.ID, "callback", sub.Callback, "consecutiveFailures", fails)
	if parked {
		s.logger.Warn("subscription parked", "subscription", sub.ID)
		suspended, _ := json.Marshal(map[string]string{"subscriptionId": sub.ID, "callback": sub.Callback})
		// Announce on the spine itself — no infinite loops: the parked
		// subscription no longer receives.
		_, _ = s.Publish(context.Background(), Event{
			EventType: "SubscriptionSuspendedEvent",
			Source:    "event-management",
			Event:     suspended,
		})
	}
}

// List returns events, optionally filtered and replayed from a time.
func (s *Spine) List(eventTypePrefix string, since time.Time, limit int) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Event{}
	for _, e := range s.ring {
		if eventTypePrefix != "" && !strings.HasPrefix(e.EventType, eventTypePrefix) {
			continue
		}
		if !since.IsZero() && e.EventTime.Before(since) {
			continue
		}
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// Subscribe registers a hub listener.
func (s *Spine) Subscribe(callback, eventTypePrefix string) (*Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.subs) >= s.cfg.MaxSubscribers {
		return nil, fmt.Errorf("spine: subscriber limit %d reached", s.cfg.MaxSubscribers)
	}
	sub := &Subscription{ID: newID("sub"), Callback: callback, EventTypePrefix: eventTypePrefix}
	s.subs[sub.ID] = sub
	return sub, nil
}

// Unsubscribe removes a listener; false when unknown.
func (s *Spine) Unsubscribe(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[id]; !ok {
		return false
	}
	delete(s.subs, id)
	delete(s.failures, id)
	return true
}

// Subscriptions snapshots the registry (parked ones included — visible
// beats vanished).
func (s *Spine) Subscriptions() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		out = append(out, *sub)
	}
	return out
}
