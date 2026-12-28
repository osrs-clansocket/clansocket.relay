package state

import (
	"maps"
	"sync"
	"time"
)

type Revocations struct {
	mu      sync.Mutex
	expires map[string]int64
}

func NewRevocations() *Revocations {
	return &Revocations{expires: make(map[string]int64)}
}

func (r *Revocations) Revoke(grantID string, expiresAt int64, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune(now)
	r.expires[grantID] = expiresAt
}

func (r *Revocations) Revoked(grantID string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune(now)
	_, ok := r.expires[grantID]
	return ok
}

func (r *Revocations) State() map[string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.expires)
}

func (r *Revocations) Take(held map[string]int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.Copy(r.expires, held)
}

func (r *Revocations) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.expires)
}

func (r *Revocations) prune(now time.Time) {
	ms := now.UnixMilli()
	for id, expiresAt := range r.expires {
		if expiresAt != 0 && ms >= expiresAt {
			delete(r.expires, id)
		}
	}
}
