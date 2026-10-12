package counters

import (
	"math"
	"sync"
	"sync/atomic"
)

type Pulse struct {
	dirty  atomic.Bool
	notify chan struct{}
}

func NewPulse() *Pulse {
	return &Pulse{notify: make(chan struct{}, 1)}
}

func (p *Pulse) Mark() {
	if p == nil || p.dirty.Load() {
		return
	}
	p.dirty.Store(true)
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Pulse) Changes() <-chan struct{} {
	return p.notify
}

func (p *Pulse) Settle() {
	p.dirty.Store(false)
}

const MeterWindowSeconds = 10

type meterSlot struct {
	second atomic.Int64
	count  atomic.Uint64
}

type Meter struct {
	pulse *Pulse
	total atomic.Uint64
	slots [MeterWindowSeconds + 2]meterSlot
}

func NewMeter(pulse *Pulse) *Meter {
	return &Meter{pulse: pulse}
}

func (m *Meter) Add(n uint64, second int64) {
	m.total.Add(n)
	slot := &m.slots[second%int64(len(m.slots))]
	if held := slot.second.Load(); held != second && slot.second.CompareAndSwap(held, second) {
		slot.count.Store(0)
	}
	slot.count.Add(n)
	m.pulse.Mark()
}

func (m *Meter) Total() uint64 {
	return m.total.Load()
}

func (m *Meter) Rate(second int64) float64 {
	var sum uint64
	for i := range m.slots {
		slot := &m.slots[i]
		if held := slot.second.Load(); held < second && held >= second-MeterWindowSeconds {
			sum += slot.count.Load()
		}
	}
	return float64(sum) / MeterWindowSeconds
}

type Keyed struct {
	pulse  *Pulse
	mu     sync.Mutex
	counts map[string]uint64
}

func NewKeyed(pulse *Pulse) *Keyed {
	return &Keyed{pulse: pulse, counts: make(map[string]uint64)}
}

func (k *Keyed) Add(key string, n uint64) {
	k.mu.Lock()
	k.counts[key] += n
	k.mu.Unlock()
	k.pulse.Mark()
}

func (k *Keyed) Get(key string) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.counts[key]
}

func (k *Keyed) Read() map[string]uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make(map[string]uint64, len(k.counts))
	for key, n := range k.counts {
		out[key] = n
	}
	return out
}

type Histogram struct {
	pulse  *Pulse
	bounds []float64
	counts []atomic.Uint64
}

func NewHistogram(pulse *Pulse, bounds ...float64) *Histogram {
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

type Cause string

type Closing struct {
	cause atomic.Pointer[Cause]
}

func (c *Closing) Mark(cause Cause) {
	c.cause.CompareAndSwap(nil, &cause)
}

func (c *Closing) Or(fallback Cause) Cause {
	if held := c.cause.Load(); held != nil {
		return *held
	}
	return fallback
}
