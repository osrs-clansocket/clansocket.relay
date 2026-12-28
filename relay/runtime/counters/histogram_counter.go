package counters

import (
	"math"
	"sync/atomic"

	"relay/runtime/signals"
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
	i := 0
	for i < len(h.bounds) && v > h.bounds[i] {
		i++
	}
	h.counts[i].Add(1)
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

func (h *Histogram) Count() uint64 {
	var total uint64
	for i := range h.counts {
		total += h.counts[i].Load()
	}
	return total
}

func (h *Histogram) Quantile(q float64) *float64 {
	total := h.Count()
	if total == 0 || len(h.bounds) == 0 {
		return nil
	}
	rank := max(uint64(math.Ceil(q*float64(total))), 1)
	bound := h.bounds[len(h.bounds)-1]
	var seen uint64
	for i := range h.counts {
		seen += h.counts[i].Load()
		if seen >= rank {
			if i < len(h.bounds) {
				bound = h.bounds[i]
			}
			break
		}
	}
	return &bound
}
