// Package caches holds the short-lived in-memory structures ingest needs.
//
// Nothing here survives a restart, and nothing here is authoritative. A cache
// that outlived the process would be persistence wearing a different name.
package caches

import (
	"sync"
	"time"
)

// Dedup drops a repeat of an event seen inside a window.
//
// This exists because the plugin can re-emit on reconnect, not because anyone
// was promised exactly-once. Fan-out is best-effort and a consumer must
// tolerate a duplicate regardless — the window trims the common case and makes
// no stronger claim than that.
type Dedup struct {
	mu     sync.Mutex
	window time.Duration
	seen   map[string]time.Time
	// sweepAt bounds the map's growth. Sweeping on a timer would need a
	// background goroutine per process for work that only matters when writes
	// are happening, so the sweep rides the write path instead.
	sweepAt time.Time
}

// NewDedup builds a Dedup over the given window.
func NewDedup(window time.Duration, now time.Time) *Dedup {
	return &Dedup{
		window:  window,
		seen:    make(map[string]time.Time),
		sweepAt: now.Add(window),
	}
}

// Fresh reports whether hash is new, and records it when it is.
//
// An empty hash is always fresh: the plugin supplies dedupHash optionally, and
// treating absent as a single repeated key would collapse every unhashed event
// in the window into one.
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

// sweep drops entries older than the window. It runs at most once per window
// rather than on every call, so a busy socket pays the walk rarely.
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

// Size reports how many hashes are held. Counters read this; nothing decides on
// it.
func (d *Dedup) Size() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.seen)
}
