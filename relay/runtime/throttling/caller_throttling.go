package throttling

import (
	"crypto/sha256"
	"sync"
	"time"

	"relay/core/constants"
)

type keyed struct {
	bucket   *Bucket
	lastSeen time.Time
}

type digest = [sha256.Size]byte

type KeyedLimiter struct {
	mu       sync.Mutex
	capacity float64
	refill   float64
	idle     time.Duration
	most     int
	entries  map[digest]*keyed
}

func NewKeyedLimiter(capacity, refillPerSec float64, idle time.Duration) *KeyedLimiter {
	return &KeyedLimiter{
		capacity: capacity,
		refill:   refillPerSec,
		idle:     idle,
		most:     constants.LimiterKeys,
		entries:  make(map[digest]*keyed),
	}
}

func (l *KeyedLimiter) Allow(key string, now time.Time) bool {
	held := sha256.Sum256([]byte(key))
	l.mu.Lock()
	l.pruneLocked(now)
	e, ok := l.entries[held]
	if !ok {
		if len(l.entries) >= l.most {
			l.mu.Unlock()
			return false
		}
		e = &keyed{bucket: NewBucket(l.capacity, l.refill, now)}
		l.entries[held] = e
	}
	e.lastSeen = now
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
