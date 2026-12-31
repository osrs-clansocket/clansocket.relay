package counters

import (
	"sync"

	"relay/runtime/signals"
)

type Breakdown struct {
	pulse  *signals.Pulse
	mu     sync.Mutex
	counts map[string]uint64
}

func NewBreakdown(pulse *signals.Pulse) *Breakdown {
	return &Breakdown{pulse: pulse, counts: make(map[string]uint64)}
}

func (k *Breakdown) Add(key string, n uint64) {
	k.mu.Lock()
	k.counts[key] += n
	k.mu.Unlock()
	k.pulse.Mark()
}

func (k *Breakdown) Take(held map[string]uint64) {
	for key, n := range held {
		k.Add(key, n)
	}
}

func (k *Breakdown) Get(key string) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.counts[key]
}

func (k *Breakdown) Read() map[string]uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make(map[string]uint64, len(k.counts))
	for key, n := range k.counts {
		out[key] = n
	}
	return out
}
