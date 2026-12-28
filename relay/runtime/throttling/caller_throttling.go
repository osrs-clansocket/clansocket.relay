package throttling

import (
	"crypto/sha256"
	"sync"
	"time"

	"relay/core/constants"
	"relay/core/rules"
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

type AddressLimiter struct {
	near *KeyedLimiter
	wide *KeyedLimiter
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

func NewAddressLimiter(capacity, refillPerSec float64, idle time.Duration) *AddressLimiter {
	return &AddressLimiter{
		near: NewKeyedLimiter(capacity, refillPerSec, idle),
		wide: NewKeyedLimiter(capacity, refillPerSec, idle),
	}
}

func (a *AddressLimiter) Allow(address string, now time.Time) bool {
	if held := a.near.entry(address, now); held != nil {
		return held.bucket.Allow(now)
	}
	return a.wide.Allow(rules.WideNetwork(address), now)
}

func (l *KeyedLimiter) Allow(key string, now time.Time) bool {
	held := l.entry(key, now)
	return held != nil && held.bucket.Allow(now)
}

func (l *KeyedLimiter) Ready(key string, now time.Time) bool {
	held := sha256.Sum256([]byte(key))
	l.mu.Lock()
	e, ok := l.entries[held]
	l.mu.Unlock()
	return !ok || e.bucket.Ready(now)
}

func (l *KeyedLimiter) entry(key string, now time.Time) *keyed {
	held := sha256.Sum256([]byte(key))
	l.mu.Lock()
	defer l.mu.Unlock()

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

func (l *KeyedLimiter) Count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

func (l *KeyedLimiter) Prune(now time.Time) {
	if l.idle <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, e := range l.entries {
		if now.Sub(e.lastSeen) > l.idle {
			delete(l.entries, k)
		}
	}
}

func (p *PromptLimiter) Prune(now time.Time) {
	p.callers.Prune(now)
	p.targets.Prune(now)
}

func (a *AddressLimiter) Prune(now time.Time) {
	a.near.Prune(now)
	a.wide.Prune(now)
}
