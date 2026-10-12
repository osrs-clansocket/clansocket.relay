package emitters

import (
	"context"
	"testing"
	"time"

	"clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/delivery/reporters"
	"clansocket-go-app/internal/delivery/types"
	identitystores "clansocket-go-app/internal/identity/stores"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
	ingeststores "clansocket-go-app/internal/ingest/stores"
)

const (
	idleWindow = 3 * time.Second
	busyWindow = 2500 * time.Millisecond
)

func newEmitter(t *testing.T, capacity int) (*Emitter, *ingestcounters.Batch) {
	t.Helper()
	pulse := ingestcounters.NewPulse()
	batches := ingestcounters.NewBatch(pulse, []string{"xp_gained"})
	reporter := reporters.New(reporters.Sources{
		Facts:       types.RelayFacts{Version: "test"},
		Batches:     batches,
		Sockets:     ingestcounters.NewSocket(pulse),
		Streams:     counters.NewSubscriber(pulse),
		Consents:    counters.NewConsent(pulse),
		Commands:    counters.NewCommand(pulse),
		Sessions:    ingeststores.NewSessions(),
		Subscribers: registries.NewSubscribers(),
		Revocations: identitystores.NewRevocations(),
	})
	e := New(reporter, pulse, time.Second, capacity)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go e.Run(ctx)
	return e, batches
}

func TestIdleRelaySendsNothing(t *testing.T) {
	e, _ := newEmitter(t, 4)
	frames, leave, ok := e.Join()
	if !ok {
		t.Fatal("the first reader was refused")
	}
	defer leave()

	select {
	case data := <-frames:
		t.Fatalf("an idle relay sent a frame: %s", data)
	case <-time.After(idleWindow):
	}
}

func TestChangeReachesTheReader(t *testing.T) {
	e, batches := newEmitter(t, 4)
	frames, leave, _ := e.Join()
	defer leave()

	batches.Accepted("xp_gained", time.Now())
	select {
	case <-frames:
	case <-time.After(2 * time.Second):
		t.Fatal("a counted event sent no frame")
	}
}

func TestBusyRelaySendsAtMostOneFramePerSecond(t *testing.T) {
	e, batches := newEmitter(t, 4)
	frames, leave, _ := e.Join()
	defer leave()

	deadline := time.Now().Add(busyWindow)
	received := 0
	for time.Now().Before(deadline) {
		batches.Accepted("xp_gained", time.Now())
		select {
		case <-frames:
			received++
		case <-time.After(10 * time.Millisecond):
		}
	}
	if limit := int(busyWindow/time.Second) + 1; received > limit {
		t.Fatalf("a busy relay sent %d frames in %v, want at most %d", received, busyWindow, limit)
	}
	if received == 0 {
		t.Fatal("a busy relay sent no frame")
	}
}

func TestReadersPastTheCapAreRefused(t *testing.T) {
	e, _ := newEmitter(t, 1)
	_, leave, ok := e.Join()
	if !ok {
		t.Fatal("the first reader was refused")
	}
	if _, _, ok := e.Join(); ok {
		t.Fatal("a reader past the cap was admitted")
	}
	leave()
	if _, _, ok := e.Join(); !ok {
		t.Fatal("a reader was refused after a seat freed")
	}
}
