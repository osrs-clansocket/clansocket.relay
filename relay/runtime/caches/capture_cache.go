package caches

import (
	"crypto/sha256"
	"sync"
)

const SnapshotKeyCapacity = 64

type digest = [sha256.Size]byte

type Snapshots struct {
	mu   sync.Mutex
	last map[digest]digest
}

func NewSnapshots() *Snapshots {
	return &Snapshots{last: make(map[digest]digest)}
}

func (s *Snapshots) Changed(key, hash string) bool {
	if hash == "" {
		return true
	}
	k := sha256.Sum256([]byte(key))
	h := sha256.Sum256([]byte(hash))
	s.mu.Lock()
	defer s.mu.Unlock()
	held, known := s.last[k]
	if known && held == h {
		return false
	}
	if known || len(s.last) < SnapshotKeyCapacity {
		s.last[k] = h
	}
	return true
}

func (s *Snapshots) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.last)
}
