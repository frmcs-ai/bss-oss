package north

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// Record is one activated resource function. The gateway is the
// write-path owner of subscriber provisioning state; this in-memory
// store is the Phase-1 embodiment (the chart's PVC-backed store driver
// replaces it when persistence lands).
type Record struct {
	ID              string
	Name            string
	Characteristics []Characteristic
	Profile         mapping.SubscriberProfile
	ProvRef         string
	Created         time.Time
	Updated         time.Time
}

// Store holds records by id with an idempotency-key index.
type Store struct {
	mu     sync.RWMutex
	byID   map[string]*Record
	byIdem map[string]string // Idempotency-Key → id
}

// NewStore builds an empty store.
func NewStore() *Store {
	return &Store{byID: map[string]*Record{}, byIdem: map[string]string{}}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "rf-" + hex.EncodeToString(b)
}

// Create inserts a record; when idemKey was seen before, the original
// record is returned with created=false (TMF630 idempotent create).
func (s *Store) Create(idemKey string, rec Record) (*Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idemKey != "" {
		if id, ok := s.byIdem[idemKey]; ok {
			return s.byID[id], false
		}
	}
	rec.ID = newID()
	now := time.Now().UTC()
	rec.Created, rec.Updated = now, now
	s.byID[rec.ID] = &rec
	if idemKey != "" {
		s.byIdem[idemKey] = rec.ID
	}
	return &rec, true
}

// Get returns the record or nil.
func (s *Store) Get(id string) *Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byID[id]
}

// List returns all records (stable enough for Phase-1 pagination-free GET).
func (s *Store) List() []*Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Record, 0, len(s.byID))
	for _, r := range s.byID {
		out = append(out, r)
	}
	return out
}

// Update replaces characteristics + profile on an existing record.
func (s *Store) Update(id string, chars []Characteristic, p mapping.SubscriberProfile) *Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[id]
	if !ok {
		return nil
	}
	rec.Characteristics = chars
	rec.Profile = p
	rec.Updated = time.Now().UTC()
	return rec
}

// Delete removes the record. Returns false when absent.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[id]; !ok {
		return false
	}
	delete(s.byID, id)
	for k, v := range s.byIdem {
		if v == id {
			delete(s.byIdem, k)
		}
	}
	return true
}
