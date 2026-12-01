// Package nrm is the MOI registry behind the Provisioning MnS: managed
// object instances keyed by class and id, attributes held as raw JSON
// (the MnS is generic by design — TS 28.622). mns-northbound is the
// read-side/registry owner; domain semantics live with the writers
// (e.g. intent-oss owns what an IntentExpectation means).
package nrm

import (
	"encoding/json"
	"sync"
	"time"
)

// MOI is one managed object instance.
type MOI struct {
	ClassName  string          `json:"className"`
	ID         string          `json:"id"`
	Attributes json.RawMessage `json:"attributes"`
	Created    time.Time       `json:"created"`
	Updated    time.Time       `json:"updated"`
}

// Store holds MOIs by class/id.
type Store struct {
	mu   sync.RWMutex
	byCl map[string]map[string]*MOI
}

// NewStore builds an empty registry.
func NewStore() *Store {
	return &Store{byCl: map[string]map[string]*MOI{}}
}

// Put upserts; returns true when the MOI already existed (modify).
func (s *Store) Put(class, id string, attrs json.RawMessage) (existed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cl, ok := s.byCl[class]
	if !ok {
		cl = map[string]*MOI{}
		s.byCl[class] = cl
	}
	now := time.Now().UTC()
	if m, ok := cl[id]; ok {
		m.Attributes = attrs
		m.Updated = now
		return true
	}
	cl[id] = &MOI{ClassName: class, ID: id, Attributes: attrs, Created: now, Updated: now}
	return false
}

// Get returns a copy or nil.
func (s *Store) Get(class, id string) *MOI {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if m, ok := s.byCl[class][id]; ok {
		c := *m
		return &c
	}
	return nil
}

// List returns copies of all MOIs of a class.
func (s *Store) List(class string) []*MOI {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*MOI, 0, len(s.byCl[class]))
	for _, m := range s.byCl[class] {
		c := *m
		out = append(out, &c)
	}
	return out
}

// Delete removes an MOI; false when absent.
func (s *Store) Delete(class, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byCl[class][id]; !ok {
		return false
	}
	delete(s.byCl[class], id)
	return true
}
