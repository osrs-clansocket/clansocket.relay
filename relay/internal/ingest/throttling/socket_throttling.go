// Package throttling bounds what one socket can cost.
//
// Every limit here is per socket or per account. A global limit would turn one
// abusive client into an outage for everyone, which is the opposite of what a
// limit is for.
package throttling

import (
	"sync"
	"time"
)

// Bucket is a token bucket over one socket's batches.
//
// A client that exceeds its bucket loses batches and keeps its socket. Closing
// the connection instead would cost more: a plugin that trips the limit during
// a busy raid would reconnect into the same load and trip it again, and the
// player loses everything in between rather than the overflow.
type Bucket struct {
	mu       sync.Mutex
	capacity float64
	tokens   float64
	refill   float64
	last     time.Time
}

// NewBucket builds a bucket holding capacity tokens, refilling at refillPerSec.
// It starts full so a freshly connected client is not immediately throttled for
// arriving during a burst it did not cause.
func NewBucket(capacity, refillPerSec float64, now time.Time) *Bucket {
	return &Bucket{
		capacity: capacity,
		tokens:   capacity,
		refill:   refillPerSec,
		last:     now,
	}
}

// Allow consumes one token, reporting whether the batch may proceed.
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

// advance credits tokens for elapsed time. A clock that moves backwards credits
// nothing rather than draining the bucket, so a time adjustment cannot lock a
// client out.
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

// AccountCap bounds concurrent sockets per account hash.
//
// One player on two machines is legitimate. One player on forty is either a bug
// or an attack, and the cap does not need to tell which to be worth having.
type AccountCap struct {
	mu    sync.Mutex
	limit int
	open  map[string]int
}

// NewAccountCap builds a cap allowing limit concurrent sockets per account.
func NewAccountCap(limit int) *AccountCap {
	return &AccountCap{limit: limit, open: make(map[string]int)}
}

// Acquire registers a socket for accountHash, reporting whether it may open.
func (c *AccountCap) Acquire(accountHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.open[accountHash] >= c.limit {
		return false
	}
	c.open[accountHash]++
	return true
}

// Release deregisters a socket. The map entry is deleted at zero so an account
// that connects once and leaves does not occupy a slot in the map forever.
func (c *AccountCap) Release(accountHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.open[accountHash]--
	if c.open[accountHash] <= 0 {
		delete(c.open, accountHash)
	}
}
