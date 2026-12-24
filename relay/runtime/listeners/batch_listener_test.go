package listeners

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/counters"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

type discardSink struct{}

func (discardSink) Forward(types.Tagged) {}

func benchBatch(events int) []byte {
	list := make([]map[string]any, events)
	for i := range list {
		list[i] = map[string]any{"type": "xp_drop", "skill": "attack", "xp": i}
	}
	data, err := json.Marshal(map[string]any{"type": "batch", "seq": 0, "tick": 1, "events": list})
	if err != nil {
		panic(fmt.Sprintf("bench batch: %v", err))
	}
	return data
}

func identifiedSession(now time.Time) *state.Session {
	sess := &state.Session{
		ID:        "bench",
		Bucket:    throttling.NewBucket(1e12, 1e12, now),
		Snapshots: caches.NewSnapshots(),
		Out:       make(chan types.Frame, 1024),
		OpenedAt:  now,
	}
	sess.SetAccount("benchhash", "BenchRsn")
	sess.Identity = types.Identity{AccountHash: "benchhash", RSN: "BenchRsn", ClanName: "Bench Clan", LoggedIn: true, ObservedAt: now.UnixMilli()}
	sess.MarkAuthenticated()
	sess.SetClan(rules.FoldClan("Bench Clan"), true)
	return sess
}

func TestBatchCountsAcceptedEventsByDeclaredType(t *testing.T) {
	pulse := signals.NewPulse()
	batches := counters.NewBatch(pulse, []string{"xp_drop"})
	l := NewSocketListener(SocketConfig{Freshness: time.Hour}, registries.NewSessions(), discardSink{}, batches, counters.NewSocket(pulse), Consents{})
	now := time.Now()

	l.consume(nil, identifiedSession(now), benchBatch(3))

	reading := batches.Read(now.Unix() + 1)
	if reading.EventsAccepted != 3 || reading.Accepted["xp_drop"] != 3 {
		t.Fatalf("the batch counted %+v, want 3 xp_drop events", reading)
	}
	if reading.EventsPerSecond <= 0 {
		t.Fatalf("the events-in rate is %v after 3 events, want above 0", reading.EventsPerSecond)
	}
	select {
	case <-pulse.Changes():
	default:
		t.Fatal("counting the batch did not mark the pulse")
	}
}

func BenchmarkBatchAccept(b *testing.B) {
	pulse := signals.NewPulse()
	benchAccept(b, NewSocketListener(SocketConfig{Freshness: time.Hour}, registries.NewSessions(), discardSink{}, counters.NewBatch(pulse, []string{"xp_drop"}), counters.NewSocket(pulse), Consents{}))
}

func BenchmarkBatchAcceptUncounted(b *testing.B) {
	benchAccept(b, NewSocketListener(SocketConfig{Freshness: time.Hour}, registries.NewSessions(), discardSink{}, noopCounters{}, noopCounters{}, Consents{}))
}

func benchAccept(b *testing.B, l *SocketListener) {
	sess := identifiedSession(time.Now())
	data := benchBatch(10)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.consume(nil, sess, data)
	}
}
