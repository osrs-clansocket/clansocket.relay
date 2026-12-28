package counters

import (
	"sync/atomic"
	"time"

	"relay/core/predicates"
	"relay/core/types"
	"relay/runtime/signals"
)

const OtherEventType = "other"

type Batch struct {
	pulse      *signals.Pulse
	known      map[string]struct{}
	accepted   *Breakdown
	refused    *Breakdown
	eventsIn   *Meter
	duplicates atomic.Uint64
	throttled  atomic.Uint64
}

func NewBatch(pulse *signals.Pulse, eventTypes []string) *Batch {
	known := make(map[string]struct{}, len(eventTypes))
	for _, t := range eventTypes {
		known[t] = struct{}{}
	}
	return &Batch{
		pulse:    pulse,
		known:    known,
		accepted: NewBreakdown(pulse),
		refused:  NewBreakdown(pulse),
		eventsIn: NewMeter(pulse),
	}
}

func (b *Batch) Accepted(eventType string, now time.Time) {
	if _, ok := b.known[eventType]; !ok {
		eventType = OtherEventType
	}
	b.accepted.Add(eventType, 1)
	b.eventsIn.Add(1, now.Unix())
}

func (b *Batch) Refused(reason predicates.Reason) {
	b.refused.Add(string(reason), 1)
}

func (b *Batch) Duplicate() {
	b.duplicates.Add(1)
	b.pulse.Mark()
}

func (b *Batch) Throttled() {
	b.throttled.Add(1)
	b.pulse.Mark()
}

func (b *Batch) Totals() types.BatchTotals {
	return types.BatchTotals{
		Accepted: b.accepted.Read(), Refused: b.refused.Read(), Events: b.eventsIn.Total(),
		Duplicates: b.duplicates.Load(), Throttled: b.throttled.Load(),
	}
}

func (b *Batch) Take(held types.BatchTotals) {
	b.accepted.Take(held.Accepted)
	b.refused.Take(held.Refused)
	b.eventsIn.Take(held.Events)
	b.duplicates.Add(held.Duplicates)
	b.throttled.Add(held.Throttled)
}

func (b *Batch) Read(second int64) types.BatchReading {
	return types.BatchReading{
		Accepted:        b.accepted.Read(),
		Refused:         b.refused.Read(),
		EventsAccepted:  b.eventsIn.Total(),
		EventsPerSecond: b.eventsIn.Rate(second),
		Duplicates:      b.duplicates.Load(),
		Throttled:       b.throttled.Load(),
	}
}
