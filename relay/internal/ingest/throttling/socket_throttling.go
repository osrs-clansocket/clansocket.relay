package throttling

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const forwardedForHeader = "X-Forwarded-For"

func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		first, _, _ := strings.Cut(r.Header.Get(forwardedForHeader), ",")
		if first = strings.TrimSpace(first); first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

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

type AccountCap struct {
	mu    sync.Mutex
	limit int
	open  map[string]int
}

func NewAccountCap(limit int) *AccountCap {
	return &AccountCap{limit: limit, open: make(map[string]int)}
}

func (c *AccountCap) Acquire(accountHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.open[accountHash] >= c.limit {
		return false
	}
	c.open[accountHash]++
	return true
}

func (c *AccountCap) Release(accountHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.open[accountHash]--
	if c.open[accountHash] <= 0 {
		delete(c.open, accountHash)
	}
}
