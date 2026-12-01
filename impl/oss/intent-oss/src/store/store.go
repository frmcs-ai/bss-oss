// Package store is the Phase-1 in-memory intent store. Transitions go
// through Transition() so the state machine cannot be bypassed —
// "state is owned here; nothing downstream may mutate it".
package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
)

const maxReportsPerIntent = 50

// Store holds intents, their report rings, and hub subscriptions.
type Store struct {
	mu      sync.RWMutex
	intents map[string]*model.Intent
	reports map[string][]model.Report
	subs    map[string]string // subscription id → callback URL
}

// New builds an empty store.
func New() *Store {
	return &Store{
		intents: map[string]*model.Intent{},
		reports: map[string][]model.Report{},
		subs:    map[string]string{},
	}
}

func newID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// CreateIntent stores a new intent in the given initial state.
func (s *Store) CreateIntent(name string, exps []model.Expectation, state model.State) *model.Intent {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	in := &model.Intent{
		ID:           newID("intent"),
		Name:         name,
		State:        state,
		Expectations: exps,
		Created:      now,
		Updated:      now,
	}
	s.intents[in.ID] = in
	return cloneIntent(in)
}

// Get returns a copy or nil.
func (s *Store) Get(id string) *model.Intent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	in, ok := s.intents[id]
	if !ok {
		return nil
	}
	return cloneIntent(in)
}

// List returns copies of all intents.
func (s *Store) List() []*model.Intent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Intent, 0, len(s.intents))
	for _, in := range s.intents {
		out = append(out, cloneIntent(in))
	}
	return out
}

// Transition moves an intent through the state machine; invalid edges
// are errors, not silent writes.
func (s *Store) Transition(id string, to model.State) (*model.Intent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, ok := s.intents[id]
	if !ok {
		return nil, fmt.Errorf("store: intent %s not found", id)
	}
	if !model.CanTransition(in.State, to) {
		return nil, fmt.Errorf("store: illegal transition %s → %s for %s", in.State, to, id)
	}
	in.State = to
	in.Updated = time.Now().UTC()
	return cloneIntent(in), nil
}

// SetServiceOrder records the TMF641 delegation ref.
func (s *Store) SetServiceOrder(id, orderRef string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in, ok := s.intents[id]; ok {
		in.ServiceOrder = orderRef
		in.Updated = time.Now().UTC()
	}
}

// UpdateExpectations replaces the expectation set (PATCH re-decompose).
func (s *Store) UpdateExpectations(id string, exps []model.Expectation) *model.Intent {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, ok := s.intents[id]
	if !ok {
		return nil
	}
	in.Expectations = exps
	in.Updated = time.Now().UTC()
	return cloneIntent(in)
}

// Delete removes the intent and its reports (post-removal tombstoning
// is the caller's concern; TMF921 GET answers 404 afterwards).
func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.intents, id)
	delete(s.reports, id)
}

// AddReport appends to the intent's report ring.
func (s *Store) AddReport(intentID string, r model.Report) model.Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = newID("report")
	r.IntentID = intentID
	ring := append(s.reports[intentID], r)
	if len(ring) > maxReportsPerIntent {
		ring = ring[len(ring)-maxReportsPerIntent:]
	}
	s.reports[intentID] = ring
	return r
}

// Reports returns the report ring, newest last.
func (s *Store) Reports(intentID string) []model.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Report{}, s.reports[intentID]...)
}

// Subscribe registers a hub callback and returns the subscription id.
func (s *Store) Subscribe(callback string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := newID("sub")
	s.subs[id] = callback
	return id
}

// Unsubscribe removes a subscription; false when unknown.
func (s *Store) Unsubscribe(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[id]; !ok {
		return false
	}
	delete(s.subs, id)
	return true
}

// Subscribers snapshots the callback URLs.
func (s *Store) Subscribers() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.subs))
	for _, cb := range s.subs {
		out = append(out, cb)
	}
	return out
}

func cloneIntent(in *model.Intent) *model.Intent {
	c := *in
	c.Expectations = append([]model.Expectation{}, in.Expectations...)
	return &c
}
