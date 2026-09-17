package caches

import (
	"sync"
	"time"
)

type Dedup struct {
	mu     sync.Mutex
	window time.Duration
	seen   map[string]time.Time
	sweepAt time.Time
}

func NewDedup(window time.Duration, now time.Time) *Dedup {
	return &Dedup{
		window:  window,
		seen:    make(map[string]time.Time),
		sweepAt: now.Add(window),
	}
}

func (d *Dedup) Fresh(hash string, now time.Time) bool {
	if hash == "" {
		return true
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.sweep(now)

	if seenAt, ok := d.seen[hash]; ok && now.Sub(seenAt) <= d.window {
		return false
	}
	d.seen[hash] = now
	return true
}

func (d *Dedup) sweep(now time.Time) {
	if now.Before(d.sweepAt) {
		return
	}
	d.sweepAt = now.Add(d.window)
	for hash, seenAt := range d.seen {
		if now.Sub(seenAt) > d.window {
			delete(d.seen, hash)
		}
	}
}

func (d *Dedup) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.seen)
}
