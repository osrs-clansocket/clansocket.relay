package throttling

import (
	"sync"
	"time"

	"relay/core/types"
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
	return b.AllowWhole(1, now)
}

func (b *Bucket) AllowWhole(count int, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.advance(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens -= float64(count)
	return true
}

func (b *Bucket) Ready(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.advance(now)
	return b.tokens >= 1
}

func (b *Bucket) Reconfigure(capacity, refillPerSec float64, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.advance(now)
	b.tokens += max(0, capacity-b.capacity)
	b.capacity = capacity
	b.refill = refillPerSec
	if b.tokens > capacity {
		b.tokens = capacity
	}
}

func (b *Bucket) State() types.BucketState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return types.BucketState{Capacity: b.capacity, Tokens: b.tokens, Refill: b.refill, Last: b.last}
}

func BucketOf(held types.BucketState) *Bucket {
	return &Bucket{capacity: held.Capacity, tokens: held.Tokens, refill: held.Refill, last: held.Last}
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
