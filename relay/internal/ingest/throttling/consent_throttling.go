package throttling

import (
	"sync"
	"time"
)

type keyed struct {
	bucket   *Bucket
	lastSeen time.Time
}

type KeyedLimiter struct {
	mu       sync.Mutex
	capacity float64
	refill   float64
	idle     time.Duration
	entries  map[string]*keyed
}

func NewKeyedLimiter(capacity, refillPerSec float64, idle time.Duration) *KeyedLimiter {
	return &KeyedLimiter{
		capacity: capacity,
		refill:   refillPerSec,
		idle:     idle,
		entries:  make(map[string]*keyed),
	}
}

func (l *KeyedLimiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	e, ok := l.entries[key]
	if !ok {
		e = &keyed{bucket: NewBucket(l.capacity, l.refill, now)}
		l.entries[key] = e
	}
	e.lastSeen = now
	l.pruneLocked(now)
	l.mu.Unlock()

	return e.bucket.Allow(now)
}

func (l *KeyedLimiter) pruneLocked(now time.Time) {
	if l.idle <= 0 {
		return
	}
	for k, e := range l.entries {
		if now.Sub(e.lastSeen) > l.idle {
			delete(l.entries, k)
		}
	}
}
