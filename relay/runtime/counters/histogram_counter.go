package counters

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"relay/core/types"
	"relay/runtime/signals"
)

const (
	RecentSlotSeconds = 300
	RecentSlots       = 12
)

type Histogram struct {
	pulse  *signals.Pulse
	bounds []float64
	counts []atomic.Uint64
}

func NewHistogram(pulse *signals.Pulse, bounds ...float64) *Histogram {
	return &Histogram{pulse: pulse, bounds: bounds, counts: make([]atomic.Uint64, len(bounds)+1)}
}

func (h *Histogram) Observe(v float64) {
	h.counts[bucket(h.bounds, v)].Add(1)
	h.pulse.Mark()
}

func (h *Histogram) Counts() []uint64 {
	held := make([]uint64, len(h.counts))
	for i := range h.counts {
		held[i] = h.counts[i].Load()
	}
	return held
}

func (h *Histogram) Take(held []uint64) {
	if len(held) != len(h.counts) {
		return
	}
	for i, n := range held {
		h.counts[i].Add(n)
	}
}

func (h *Histogram) Quantile(q float64) *float64 {
	return quantile(h.bounds, h.Counts(), q)
}

type Recent struct {
	pulse  *signals.Pulse
	bounds []float64
	mu     sync.Mutex
	slots  [RecentSlots]types.RecentSlot
}

func NewRecent(pulse *signals.Pulse, bounds ...float64) *Recent {
	return &Recent{pulse: pulse, bounds: bounds}
}

func (r *Recent) Observe(v float64, second int64) {
	r.mu.Lock()
	if counts := r.slot(second / RecentSlotSeconds); counts != nil {
		counts[bucket(r.bounds, v)]++
	}
	r.mu.Unlock()
	r.pulse.Mark()
}

func (r *Recent) Slots() []types.RecentSlot {
	r.mu.Lock()
	defer r.mu.Unlock()
	var held []types.RecentSlot
	for _, slot := range r.slots {
		if slot.Counts != nil {
			held = append(held, types.RecentSlot{Period: slot.Period, Counts: slices.Clone(slot.Counts)})
		}
	}
	return held
}

func (r *Recent) Take(held []types.RecentSlot) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, slot := range held {
		if slot.Period < 0 || len(slot.Counts) != len(r.bounds)+1 {
			continue
		}
		counts := r.slot(slot.Period)
		for i := range counts {
			counts[i] += slot.Counts[i]
		}
	}
}

func (r *Recent) Quantiles(second int64, shares ...float64) []*float64 {
	period := second / RecentSlotSeconds
	sum := make([]uint64, len(r.bounds)+1)
	r.mu.Lock()
	for _, slot := range r.slots {
		if slot.Period > period-RecentSlots && slot.Period <= period {
			for i, n := range slot.Counts {
				sum[i] += n
			}
		}
	}
	r.mu.Unlock()
	read := make([]*float64, len(shares))
	for i, share := range shares {
		read[i] = quantile(r.bounds, sum, share)
	}
	return read
}

func (r *Recent) slot(period int64) []uint64 {
	slot := &r.slots[period%RecentSlots]
	if slot.Counts != nil && slot.Period > period {
		return nil
	}
	if slot.Counts == nil || slot.Period < period {
		*slot = types.RecentSlot{Period: period, Counts: make([]uint64, len(r.bounds)+1)}
	}
	return slot.Counts
}

func bucket(bounds []float64, v float64) int {
	i := 0
	for i < len(bounds) && v > bounds[i] {
		i++
	}
	return i
}

func quantile(bounds []float64, counts []uint64, q float64) *float64 {
	var total uint64
	for _, n := range counts {
		total += n
	}
	if total == 0 || len(bounds) == 0 {
		return nil
	}
	rank := max(uint64(math.Ceil(q*float64(total))), 1)
	bound := bounds[len(bounds)-1]
	var seen uint64
	for i, n := range counts {
		seen += n
		if seen >= rank {
			if i < len(bounds) {
				bound = bounds[i]
			}
			break
		}
	}
	return &bound
}
