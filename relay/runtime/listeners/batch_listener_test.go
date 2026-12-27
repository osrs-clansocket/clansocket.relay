package listeners

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"relay/core/constants"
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

func TestEveryPluginEventReachesTheClanStream(t *testing.T) {
	wire := readPluginWire(t)
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	events := make([]map[string]any, 0, len(wire.Events))
	for i, ev := range wire.Events {
		if ev.Type == constants.TypeIdentity {
			events = append(events, identityEvent("h-1", "Bane", "Varietyz", "Owner"))
			continue
		}
		body := map[string]any{"type": ev.Type}
		for _, name := range ev.Fields {
			body[name] = fmt.Sprintf("value-%d-%s", i, name)
		}
		if ev.Type == constants.TypeLoginState {
			body["state"] = constants.StateLoggedIn
		}
		events = append(events, body)
	}
	send(ctx, t, conn, batch(2, events...))

	waitFor(t, func() bool {
		seen := h.sink.types()
		for _, ev := range wire.Events {
			if seen[ev.Type] == 0 {
				return false
			}
		}
		return true
	})
}

func TestReplayedBatchIsDroppedAndARestartIsAccepted(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": 10, "delta": 10}
	send(ctx, t, conn, batch(5, xp))
	send(ctx, t, conn, batch(5, xp))
	send(ctx, t, conn, batch(1, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 2 })
	time.Sleep(50 * time.Millisecond)
	if got := h.sink.types()["xp_gained"]; got != 2 {
		t.Fatalf("the replayed batch was forwarded: %d xp events, want 2", got)
	}
}

func TestRepeatedSnapshotIsDropped(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	stats := map[string]any{"type": "stats", "hash": "s-1", "skills": []int{}}
	send(ctx, t, conn, batch(2, stats))
	send(ctx, t, conn, batch(3, stats))
	send(ctx, t, conn, batch(4, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 1 })
	if got := h.sink.types()["stats"]; got != 1 {
		t.Fatalf("a repeated snapshot was forwarded %d times, want once", got)
	}
}

func marked(seq int, run string, origin int, events ...map[string]any) map[string]any {
	frame := batch(seq, events...)
	frame["run"] = run
	frame["origin"] = origin
	return frame
}

func TestABatchResentOnANewSocketReachesTheClanOnceAndIsAcknowledged(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": 10, "delta": 10}

	first := h.dial(ctx, t)
	authenticate(ctx, t, first)
	send(ctx, t, first, marked(2, "run-1", 2, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 1 })
	_ = first.CloseNow()

	second := h.dial(ctx, t)
	authenticate(ctx, t, second)
	send(ctx, t, second, marked(2, "run-1", 2, xp))
	if frame := readFlat(ctx, t, second); frame["type"] != constants.TypeAck || frame["seq"] != float64(2) {
		t.Fatalf("the resent batch was answered with %v, want the ack of batch 2", frame)
	}
	send(ctx, t, second, marked(3, "run-1", 3, xp))
	send(ctx, t, second, marked(4, "run-2", 1, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 3 })
	time.Sleep(50 * time.Millisecond)
	if got := h.sink.types()["xp_gained"]; got != 3 {
		t.Fatalf("the clan stream received %d xp events, want 3: the resent batch once, the next batch and a new run", got)
	}
}

type countingSink struct{ forwarded int }

func (s *countingSink) Forward(types.Tagged) { s.forwarded++ }

func markedFrame(seq int64, run string, origin int64, controls ...map[string]any) []byte {
	xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": 10, "delta": 10}
	data, err := json.Marshal(map[string]any{"type": "batch", "seq": seq, "tick": 1, "run": run, "origin": origin, "events": append(controls, xp)})
	if err != nil {
		panic(fmt.Sprintf("marked frame: %v", err))
	}
	return data
}

func acknowledged(out chan types.Frame) []string {
	var seqs []string
	for {
		select {
		case frame := <-out:
			if frame.Type == constants.TypeAck {
				seqs = append(seqs, string(frame.Fields[constants.FieldSeq]))
			}
		default:
			return seqs
		}
	}
}

func TestABatchRefusedForAStaleIdentityIsNotAcknowledgedAndItsResendIsForwardedOnce(t *testing.T) {
	now := time.Now()
	sink := &countingSink{}
	l := NewSocketListener(SocketConfig{Freshness: time.Minute}, registries.NewSessions(), sink, noopCounters{}, noopCounters{}, Consents{})
	sess := identifiedSession(now.Add(-time.Hour))

	l.consume(nil, sess, markedFrame(2, "run-1", 2))
	if seqs := acknowledged(sess.Out); len(seqs) != 0 || sink.forwarded != 0 {
		t.Fatalf("a refused batch was acknowledged %v and forwarded %d times, want neither", seqs, sink.forwarded)
	}

	sess.Identity.ObservedAt = now.UnixMilli()
	l.consume(nil, sess, markedFrame(3, "run-1", 2))
	if seqs := acknowledged(sess.Out); len(seqs) != 1 || seqs[0] != "3" || sink.forwarded != 1 {
		t.Fatalf("the resend was acknowledged %v and forwarded %d times, want the ack of batch 3 and one event", seqs, sink.forwarded)
	}
}

func TestALoginStateLeavesOnceWithItsBatchAndALogoutLeavesOneRefusedForGood(t *testing.T) {
	now := time.Now()
	sink := &countingSink{}
	l := NewSocketListener(SocketConfig{Freshness: time.Minute}, registries.NewSessions(), sink, noopCounters{}, noopCounters{}, Consents{})
	sess := identifiedSession(now.Add(-time.Hour))
	login := map[string]any{"type": constants.TypeLoginState, "state": constants.StateLoggedIn}

	l.consume(nil, sess, markedFrame(2, "run-1", 2, login))
	if sink.forwarded != 0 {
		t.Fatalf("a batch that is sent again forwarded %d events at its refusal, want none", sink.forwarded)
	}
	sess.Identity.ObservedAt = now.UnixMilli()
	l.consume(nil, sess, markedFrame(3, "run-1", 2, login))
	if sink.forwarded != 2 {
		t.Fatalf("the resend brought the clan to %d events, want the login state and the experience once each", sink.forwarded)
	}

	logout := map[string]any{"type": constants.TypeLoginState, "state": constants.StateLoginScreen}
	l.consume(nil, sess, markedFrame(4, "run-1", 3, logout))
	if sink.forwarded != 3 {
		t.Fatalf("a logout in a batch refused for good brought the clan to %d events, want 3", sink.forwarded)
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
