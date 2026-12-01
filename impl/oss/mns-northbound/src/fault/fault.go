// Package fault is the Fault Supervision MnS (TS 28.532 §11.2 flavour,
// alarm model per TS 28.111 subset): producers notify alarms in, the
// NOC reads/acks them, subscribers get webhooks, and — single-spine
// rule — every alarm also fans out as a TMF688 event.
package fault

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// Severities per ITU-T X.733 / TS 28.111.
var severities = map[string]bool{
	"CRITICAL": true, "MAJOR": true, "MINOR": true,
	"WARNING": true, "INDETERMINATE": true, "CLEARED": true,
}

// Alarm is the stored record.
type Alarm struct {
	AlarmID           string    `json:"alarmId"`
	ObjectClass       string    `json:"alarmedObjectClass"`
	ObjectInstance    string    `json:"alarmedObjectInstance"`
	ProbableCause     string    `json:"probableCause"`
	PerceivedSeverity string    `json:"perceivedSeverity"`
	SpecificProblem   string    `json:"specificProblem,omitempty"`
	AckState          string    `json:"ackState"` // ACKNOWLEDGED | UNACKNOWLEDGED
	RaisedTime        time.Time `json:"alarmRaisedTime"`
	ChangedTime       time.Time `json:"alarmChangedTime"`
}

// Config for the cache.
type Config struct {
	MaxAlarms      int
	MaxSubscribers int
	Logger         *slog.Logger
}

// Cache is the alarm list + subscription fan-out.
type Cache struct {
	cfg     Config
	emitter *events.Emitter
	logger  *slog.Logger

	mu     sync.RWMutex
	alarms map[string]*Alarm
	order  []string          // insertion order for ring eviction
	subs   map[string]string // id → consumerReference (webhook URL)
}

// New builds the cache.
func New(cfg Config, emitter *events.Emitter) *Cache {
	if cfg.MaxAlarms <= 0 {
		cfg.MaxAlarms = 100000
	}
	if cfg.MaxSubscribers <= 0 {
		cfg.MaxSubscribers = 64
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Cache{cfg: cfg, emitter: emitter, logger: logger,
		alarms: map[string]*Alarm{}, subs: map[string]string{}}
}

func newID(prefix string) string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// Notify ingests notifyNewAlarm / notifyChangedAlarm. Alarms correlate
// on (objectInstance, probableCause): a re-notification updates
// severity, CLEARED clears.
func (c *Cache) Notify(ctx context.Context, a Alarm) (*Alarm, error) {
	if a.ObjectInstance == "" || a.ProbableCause == "" {
		return nil, fmt.Errorf("fault: alarmedObjectInstance and probableCause required")
	}
	if !severities[a.PerceivedSeverity] {
		return nil, fmt.Errorf("fault: perceivedSeverity %q not in X.733 set", a.PerceivedSeverity)
	}
	now := time.Now().UTC()
	key := a.ObjectInstance + "|" + a.ProbableCause

	c.mu.Lock()
	existing := c.alarms[key]
	var out *Alarm
	eventType := "AlarmEvent"
	if existing == nil {
		a.AlarmID = newID("alarm")
		a.AckState = "UNACKNOWLEDGED"
		a.RaisedTime, a.ChangedTime = now, now
		c.alarms[key] = &a
		c.order = append(c.order, key)
		// Ring eviction: oldest first.
		if len(c.order) > c.cfg.MaxAlarms {
			evict := c.order[0]
			c.order = c.order[1:]
			delete(c.alarms, evict)
		}
		out = &a
	} else {
		existing.PerceivedSeverity = a.PerceivedSeverity
		existing.ChangedTime = now
		if a.SpecificProblem != "" {
			existing.SpecificProblem = a.SpecificProblem
		}
		if a.PerceivedSeverity == "CLEARED" {
			eventType = "AlarmClearedEvent"
		}
		out = existing
	}
	cp := *out
	c.mu.Unlock()

	c.emitter.Emit(ctx, eventType, cp)
	c.fanOut(eventType, cp)
	return &cp, nil
}

// List returns alarms, optionally filtered by severity and ackState.
func (c *Cache) List(severity, ackState string) []Alarm {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []Alarm{}
	for _, key := range c.order {
		a, ok := c.alarms[key]
		if !ok {
			continue
		}
		if severity != "" && a.PerceivedSeverity != severity {
			continue
		}
		if ackState != "" && a.AckState != ackState {
			continue
		}
		out = append(out, *a)
	}
	return out
}

// Ack acknowledges by alarmId; nil when unknown.
func (c *Cache) Ack(ctx context.Context, alarmID string) *Alarm {
	c.mu.Lock()
	var found *Alarm
	for _, a := range c.alarms {
		if a.AlarmID == alarmID {
			a.AckState = "ACKNOWLEDGED"
			a.ChangedTime = time.Now().UTC()
			cp := *a
			found = &cp
			break
		}
	}
	c.mu.Unlock()
	if found != nil {
		c.emitter.Emit(ctx, "AlarmAckStateChangedEvent", *found)
	}
	return found
}

// Subscribe registers a consumer webhook (TS 28.532 §11.2.2).
func (c *Cache) Subscribe(consumerReference string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.subs) >= c.cfg.MaxSubscribers {
		return "", fmt.Errorf("fault: subscriber limit %d reached", c.cfg.MaxSubscribers)
	}
	id := newID("sub")
	c.subs[id] = consumerReference
	return id, nil
}

// Unsubscribe removes a subscription; false when unknown.
func (c *Cache) Unsubscribe(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.subs[id]; !ok {
		return false
	}
	delete(c.subs, id)
	return true
}

// fanOut posts the notification to every subscriber, best-effort.
func (c *Cache) fanOut(eventType string, a Alarm) {
	c.mu.RLock()
	targets := make([]string, 0, len(c.subs))
	for _, ref := range c.subs {
		targets = append(targets, ref)
	}
	c.mu.RUnlock()
	if len(targets) == 0 {
		return
	}
	body, _ := json.Marshal(map[string]interface{}{"notificationType": eventType, "alarm": a})
	for _, ref := range targets {
		go func(url string) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				c.logger.Warn("alarm notification failed", "consumer", url, "err", err)
				return
			}
			_ = resp.Body.Close()
		}(ref)
	}
}
