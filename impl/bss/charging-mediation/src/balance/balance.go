// Package balance is the TMF654 prepay balance side of the online leg:
// buckets per subscriber, reserve→consume semantics with quota grants.
// Phase-1 embeds the bucket store (the prepay-balance component slot
// takes it over when implemented — the interface here is the seam).
package balance

import (
	"fmt"
	"sync"
)

// Bucket is one subscriber's prepaid volume (bytes).
type Bucket struct {
	Supi     string `json:"supi"`
	Total    int64  `json:"totalVolume"`
	Used     int64  `json:"usedVolume"`
	Reserved int64  `json:"reservedVolume"`
}

// Remaining is what can still be granted.
func (b *Bucket) Remaining() int64 { return b.Total - b.Used - b.Reserved }

// Store holds buckets.
type Store struct {
	mu      sync.Mutex
	buckets map[string]*Bucket
}

// NewStore builds an empty store.
func NewStore() *Store { return &Store{buckets: map[string]*Bucket{}} }

// TopUp creates or grows a bucket (TMF654 top-up).
func (s *Store) TopUp(supi string, volume int64) *Bucket {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[supi]
	if !ok {
		b = &Bucket{Supi: supi}
		s.buckets[supi] = b
	}
	b.Total += volume
	cp := *b
	return &cp
}

// Get returns a copy or nil.
func (s *Store) Get(supi string) *Bucket {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.buckets[supi]; ok {
		cp := *b
		return &cp
	}
	return nil
}

// Reserve grants up to requested volume; granted may be smaller when
// the bucket runs low (final grant), zero when exhausted.
func (s *Store) Reserve(supi string, requested int64) (granted int64, final bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[supi]
	if !ok {
		return 0, true, fmt.Errorf("balance: no bucket for %s", supi)
	}
	rem := b.Remaining()
	if rem <= 0 {
		return 0, true, nil
	}
	granted = requested
	if rem < requested {
		granted = rem
		final = true
	}
	b.Reserved += granted
	return granted, final, nil
}

// Consume settles used volume against a reservation and releases the
// unused remainder.
func (s *Store) Consume(supi string, reserved, used int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[supi]
	if !ok {
		return fmt.Errorf("balance: no bucket for %s", supi)
	}
	if used > reserved {
		used = reserved // never bill beyond the grant
	}
	b.Reserved -= reserved
	if b.Reserved < 0 {
		b.Reserved = 0
	}
	b.Used += used
	return nil
}
