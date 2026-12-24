package throttling

import (
	"crypto/sha256"
	"sync"
	"time"

	"relay/core/constants"
)

type Bucket struct {
	mu       sync.Mutex
	capacity float64
	tokens   float64
	refill   float64
	last     time.Time
}

func NewBucket(capacity, refillPerSec float64, now time.Time) *Bucket {
	return &Bucket{
		capacity: capacity,
		tokens:   capacity,
		refill:   refillPerSec,
		last:     now,
	}
}

func (b *Bucket) Allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.advance(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (b *Bucket) Reconfigure(capacity, refillPerSec float64, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.advance(now)
	b.capacity = capacity
	b.refill = refillPerSec
	if b.tokens > capacity {
		b.tokens = capacity
	}
}

func (b *Bucket) advance(now time.Time) {
	elapsed := now.Sub(b.last).Seconds()
	if elapsed <= 0 {
		return
	}
	b.last = now
	b.tokens += elapsed * b.refill
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}
}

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
