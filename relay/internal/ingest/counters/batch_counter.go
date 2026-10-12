package counters

import (
	"sync/atomic"
	"time"

	"clansocket-go-app/internal/ingest/guards"
)

const OtherEventType = "other"

type Batch struct {
	pulse      *Pulse
	known      map[string]struct{}
	accepted   *Keyed
	refused    *Keyed
	eventsIn   *Meter
	duplicates atomic.Uint64
	throttled  atomic.Uint64
}

func NewBatch(pulse *Pulse, eventTypes []string) *Batch {
	known := make(map[string]struct{}, len(eventTypes))
	for _, t := range eventTypes {
		known[t] = struct{}{}
	}
	return &Batch{
		pulse:    pulse,
		known:    known,
		accepted: NewKeyed(pulse),
		refused:  NewKeyed(pulse),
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

func (b *Batch) Refused(reason guards.Reason) {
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

type BatchReading struct {
	Accepted        map[string]uint64
	Refused         map[string]uint64
	EventsAccepted  uint64
	EventsPerSecond float64
	Duplicates      uint64
	Throttled       uint64
}

func (b *Batch) Read(second int64) BatchReading {
	return BatchReading{
		Accepted:        b.accepted.Read(),
		Refused:         b.refused.Read(),
		EventsAccepted:  b.eventsIn.Total(),
		EventsPerSecond: b.eventsIn.Rate(second),
		Duplicates:      b.duplicates.Load(),
		Throttled:       b.throttled.Load(),
	}
}
