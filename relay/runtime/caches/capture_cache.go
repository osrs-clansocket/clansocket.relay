package caches

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
)

const SnapshotKeyCapacity = 64

var ErrNoDigest = errors.New("a snapshot holds no digest")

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

func (s *Snapshots) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.last)
}

func (s *Snapshots) State() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := make(map[string]string, len(s.last))
	for key, hash := range s.last {
		held[hex.EncodeToString(key[:])] = hex.EncodeToString(hash[:])
	}
	return held
}

func SnapshotsOf(held map[string]string) (*Snapshots, error) {
	snapshots := NewSnapshots()
	for key, hash := range held {
		var k, h digest
		if !isDigest(k[:], key) || !isDigest(h[:], hash) {
			return nil, ErrNoDigest
		}
		snapshots.last[k] = h
	}
	return snapshots, nil
}

func isDigest(into []byte, text string) bool {
	if len(text) != hex.EncodedLen(len(into)) {
		return false
	}
	_, err := hex.Decode(into, []byte(text))
	return err == nil
}

func (s *Snapshots) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.last)
}
