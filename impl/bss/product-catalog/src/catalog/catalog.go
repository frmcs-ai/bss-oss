// Package catalog is the TMF620 domain: offerings, product specs, and
// prices with the two rules the rest of the studio depends on —
// lifecycle-gated orderability and immutable published versions
// (attribute changes after activation are rejected; corrections are
// new versions). productOfferingPrice is the single rating authority.
package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Lifecycle states per TMF620.
var lifecycleOrder = []string{"inStudy", "inDesign", "inTest", "active", "launched", "retired", "obsolete"}

func lifecycleIndex(s string) int {
	for i, v := range lifecycleOrder {
		if v == s {
			return i
		}
	}
	return -1
}

// CanTransition allows only forward movement through the lifecycle.
func CanTransition(from, to string) bool {
	fi, ti := lifecycleIndex(from), lifecycleIndex(to)
	return fi >= 0 && ti > fi
}

// Immutable reports whether an entity in this state rejects attribute
// changes (published versions never mutate).
func Immutable(state string) bool {
	return lifecycleIndex(state) >= lifecycleIndex("active")
}

// Characteristic mirrors the TMF name/value pair.
type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Spec is a productSpecification: the bridge to the OSS service
// catalog via CFS serviceSpecification refs.
type Spec struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Version         string    `json:"version,omitempty"`
	LifecycleStatus string    `json:"lifecycleStatus"`
	ServiceSpecRefs []string  `json:"serviceSpecificationRef"`
	Created         time.Time `json:"created"`
	Updated         time.Time `json:"lastUpdate"`
}

// Price is a productOfferingPrice — the rating authority.
type Price struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	PriceType       string    `json:"priceType"` // recurring | oneTime | usage
	Value           float64   `json:"value"`
	Unit            string    `json:"unit"`
	Version         string    `json:"version,omitempty"`
	LifecycleStatus string    `json:"lifecycleStatus"`
	Created         time.Time `json:"created"`
	Updated         time.Time `json:"lastUpdate"`
}

// Offering is a productOffering.
type Offering struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Version         string    `json:"version,omitempty"`
	LifecycleStatus string    `json:"lifecycleStatus"`
	SpecRef         string    `json:"productSpecificationRef"`
	PriceRefs       []string  `json:"productOfferingPriceRef,omitempty"`
	Created         time.Time `json:"created"`
	Updated         time.Time `json:"lastUpdate"`
}

// Store holds the three entity kinds.
type Store struct {
	mu        sync.RWMutex
	specs     map[string]*Spec
	prices    map[string]*Price
	offerings map[string]*Offering
}

// NewStore builds an empty catalog.
func NewStore() *Store {
	return &Store{specs: map[string]*Spec{}, prices: map[string]*Price{}, offerings: map[string]*Offering{}}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// --- specs -------------------------------------------------------------

// CreateSpec stores a new productSpecification (initial state inDesign
// unless given).
func (s *Store) CreateSpec(in Spec) *Spec {
	s.mu.Lock()
	defer s.mu.Unlock()
	in.ID = newID("spec")
	if in.LifecycleStatus == "" {
		in.LifecycleStatus = "inDesign"
	}
	now := time.Now().UTC()
	in.Created, in.Updated = now, now
	s.specs[in.ID] = &in
	c := in
	return &c
}

// GetSpec returns a copy or nil.
func (s *Store) GetSpec(id string) *Spec {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.specs[id]; ok {
		c := *v
		return &c
	}
	return nil
}

// --- prices ------------------------------------------------------------

// CreatePrice stores a new productOfferingPrice.
func (s *Store) CreatePrice(in Price) (*Price, error) {
	if in.PriceType != "recurring" && in.PriceType != "oneTime" && in.PriceType != "usage" {
		return nil, fmt.Errorf("catalog: priceType %q must be recurring|oneTime|usage", in.PriceType)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	in.ID = newID("pop")
	if in.LifecycleStatus == "" {
		in.LifecycleStatus = "inDesign"
	}
	now := time.Now().UTC()
	in.Created, in.Updated = now, now
	s.prices[in.ID] = &in
	c := in
	return &c, nil
}

// GetPrice returns a copy or nil.
func (s *Store) GetPrice(id string) *Price {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.prices[id]; ok {
		c := *v
		return &c
	}
	return nil
}

// --- offerings ----------------------------------------------------------

// CreateOffering stores a new productOffering after checking its refs
// resolve inside the catalog (dangling refs are publish-time bugs).
func (s *Store) CreateOffering(in Offering) (*Offering, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.specs[in.SpecRef]; !ok {
		return nil, fmt.Errorf("catalog: productSpecificationRef %q does not resolve", in.SpecRef)
	}
	for _, p := range in.PriceRefs {
		if _, ok := s.prices[p]; !ok {
			return nil, fmt.Errorf("catalog: productOfferingPriceRef %q does not resolve", p)
		}
	}
	in.ID = newID("offer")
	if in.LifecycleStatus == "" {
		in.LifecycleStatus = "inDesign"
	}
	now := time.Now().UTC()
	in.Created, in.Updated = now, now
	s.offerings[in.ID] = &in
	c := in
	return &c, nil
}

// GetOffering returns a copy or nil.
func (s *Store) GetOffering(id string) *Offering {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.offerings[id]; ok {
		c := *v
		return &c
	}
	return nil
}

// ListOfferings returns copies of all offerings.
func (s *Store) ListOfferings() []*Offering {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Offering, 0, len(s.offerings))
	for _, v := range s.offerings {
		c := *v
		out = append(out, &c)
	}
	return out
}

// Transition moves any entity kind through the lifecycle; forward only.
func (s *Store) Transition(kind, id, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var cur *string
	var touch *time.Time
	switch kind {
	case "productOffering":
		if v, ok := s.offerings[id]; ok {
			cur, touch = &v.LifecycleStatus, &v.Updated
		}
	case "productSpecification":
		if v, ok := s.specs[id]; ok {
			cur, touch = &v.LifecycleStatus, &v.Updated
		}
	case "productOfferingPrice":
		if v, ok := s.prices[id]; ok {
			cur, touch = &v.LifecycleStatus, &v.Updated
		}
	}
	if cur == nil {
		return fmt.Errorf("catalog: %s %s not found", kind, id)
	}
	if !CanTransition(*cur, to) {
		return fmt.Errorf("catalog: illegal lifecycle transition %s → %s", *cur, to)
	}
	*cur = to
	*touch = time.Now().UTC()
	return nil
}
