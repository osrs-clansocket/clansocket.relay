package counters

import (
	"sync"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/guards"
)

type Batch struct {
	mu         sync.Mutex
	accepted   map[string]int64
	refused    map[guards.Reason]int64
	duplicates int64
	throttled  int64
}

func NewBatch() *Batch {
	return &Batch{
		accepted: make(map[string]int64),
		refused:  make(map[guards.Reason]int64),
	}
}

func (i *Batch) Accepted(_ string, eventType string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.accepted[eventType]++
}

func (i *Batch) Refused(reason guards.Reason) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.refused[reason]++
}

func (i *Batch) Duplicate() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.duplicates++
}

func (i *Batch) Throttled() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.throttled++
}

type Snapshot struct {
	Accepted   map[string]int64
	Refused    map[string]int64
	Duplicates int64
	Throttled  int64
}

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
