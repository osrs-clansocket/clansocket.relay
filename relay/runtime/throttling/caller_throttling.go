package throttling

import (
	"crypto/sha256"
	"sync"
	"time"

	"relay/core/constants"
)

const pairSeparator = "\x00"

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

type PromptLimiter struct {
	callers *KeyedLimiter
	targets *KeyedLimiter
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

func NewPromptLimiter(callers, targets *KeyedLimiter) *PromptLimiter {
	return &PromptLimiter{callers: callers, targets: targets}
}

func (p *PromptLimiter) Allow(address, target string, now time.Time) bool {
	caller := p.callers.entry(address+pairSeparator+target, now)
	if caller != nil && !caller.bucket.Allow(now) {
		return false
	}
	return p.targets.Allow(target, now)
}

func (l *KeyedLimiter) Allow(key string, now time.Time) bool {
	held := l.entry(key, now)
	return held != nil && held.bucket.Allow(now)
}

func (l *KeyedLimiter) entry(key string, now time.Time) *keyed {
	held := sha256.Sum256([]byte(key))
	l.mu.Lock()
	defer l.mu.Unlock()

	l.pruneLocked(now)
	e, ok := l.entries[held]
	if !ok {
		if len(l.entries) >= l.most {
			return nil
		}
		e = &keyed{bucket: NewBucket(l.capacity, l.refill, now)}
		l.entries[held] = e
	}
	e.lastSeen = now
	return e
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
