// Package counters records what happened, never what it was.
//
// Counts and shapes are safe to hold; payload content is not. Every label here
// is drawn from a closed set — clan id, event type, refusal reason — so the
// metric cardinality is bounded by things we control rather than by what a
// client sends.
package counters

import (
	"sync"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/guards"
)

// Batch tallies the ingest path.
type Batch struct {
	mu         sync.Mutex
	accepted   map[string]int64
	refused    map[guards.Reason]int64
	duplicates int64
	throttled  int64
}

// NewBatch builds an empty tally.
func NewBatch() *Batch {
	return &Batch{
		accepted: make(map[string]int64),
		refused:  make(map[guards.Reason]int64),
	}
}

// Accepted records one payload admitted and forwarded.
//
// The key is the event type alone rather than clan plus type: clan id is
// unbounded in cardinality as the platform grows, and a per-clan counter series
// would grow with every clan that ever connected.
func (i *Batch) Accepted(_ string, eventType string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.accepted[eventType]++
}

// Refused records one batch turned away by the gate.
func (i *Batch) Refused(reason guards.Reason) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.refused[reason]++
}

// Duplicate records one event dropped inside the dedup window.
func (i *Batch) Duplicate() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.duplicates++
}

// Throttled records one batch dropped by a socket's token bucket.
func (i *Batch) Throttled() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.throttled++
}

// Snapshot is a readable copy of the tallies.
type Snapshot struct {
	Accepted   map[string]int64
	Refused    map[string]int64
	Duplicates int64
	Throttled  int64
}

// Read copies the current tallies. Maps are copied rather than returned so a
// reader cannot mutate the live counters by holding the reference.
func (i *Batch) Read() Snapshot {
	i.mu.Lock()
	defer i.mu.Unlock()

	out := Snapshot{
		Accepted:   make(map[string]int64, len(i.accepted)),
		Refused:    make(map[string]int64, len(i.refused)),
		Duplicates: i.duplicates,
		Throttled:  i.throttled,
	}
	for k, v := range i.accepted {
		out.Accepted[k] = v
	}
	for k, v := range i.refused {
		out.Refused[string(k)] = v
	}
	return out
}
