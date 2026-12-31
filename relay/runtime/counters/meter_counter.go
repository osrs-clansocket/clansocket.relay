package counters

import (
	"sync/atomic"

	"relay/runtime/signals"
)

const MeterWindowSeconds = 10

type meterSlot struct {
	second atomic.Int64
	count  atomic.Uint64
}

type Meter struct {
	pulse *signals.Pulse
	total atomic.Uint64
	slots [MeterWindowSeconds + 2]meterSlot
}

func NewMeter(pulse *signals.Pulse) *Meter {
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

func (m *Meter) Take(total uint64) {
	m.total.Add(total)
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
