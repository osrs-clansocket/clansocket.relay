package emitters

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"clansocket-go-app/internal/delivery/reporters"
	"clansocket-go-app/internal/delivery/types"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
)

const readerBuffer = 4

type Emitter struct {
	reporter *reporters.Reporter
	pulse    *ingestcounters.Pulse
	interval time.Duration
	capacity int

	mu      sync.Mutex
	readers map[chan []byte]struct{}
}

func New(reporter *reporters.Reporter, pulse *ingestcounters.Pulse, interval time.Duration, capacity int) *Emitter {
	return &Emitter{
		reporter: reporter,
		pulse:    pulse,
		interval: interval,
		capacity: capacity,
		readers:  make(map[chan []byte]struct{}),
	}
}

func (e *Emitter) Snapshot(now time.Time) types.Stats {
	return e.reporter.Snapshot(now)
}

func (e *Emitter) Frame(now time.Time) []byte {
	data, err := json.Marshal(e.reporter.Snapshot(now))
	if err != nil {
		return nil
	}
	return data
}

func (e *Emitter) Join() (<-chan []byte, func(), bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.readers) >= e.capacity {
		return nil, nil, false
	}
	ch := make(chan []byte, readerBuffer)
	e.readers[ch] = struct{}{}
	leave := func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.readers, ch)
	}
	return ch, leave, true
}

func (e *Emitter) Readers() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.readers)
}

func (e *Emitter) Run(ctx context.Context) {
	var follow <-chan time.Time
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.pulse.Changes():
		case <-follow:
		}
		follow = nil

		if wait := e.interval - time.Since(last); wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		e.pulse.Settle()
		if e.Readers() == 0 {
			continue
		}

		now := time.Now()
		snap := e.reporter.Snapshot(now)
		data, err := json.Marshal(snap)
		if err != nil {
			continue
		}
		e.broadcast(data)
		last = now
		if e.reporter.Moving(snap) {
			follow = time.After(e.interval)
		}
	}
}

func (e *Emitter) broadcast(data []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.readers {
		select {
		case ch <- data:
		default:
		}
	}
}
