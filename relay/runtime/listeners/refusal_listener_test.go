package listeners

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/types"
	"relay/runtime/registries"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

func TestHelloWithAnotherProtocolIsRefused(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, map[string]any{"type": "hello", "protocolVersion": constants.ProtocolVersion + 1})
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeError || !strings.HasPrefix(fmt.Sprint(frame["reason"]), constants.ReasonProtocolPrefix) {
		t.Fatalf("a mismatched hello was answered with %v, want a protocol error", frame)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("a mismatched hello left the socket open: %v", err)
	}
}

func TestUnknownFrameIsAnsweredWithAnError(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, map[string]any{"type": "something_new"})
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeError || frame["reason"] != constants.ReasonUnknownType {
		t.Fatalf("an unknown frame was answered with %v", frame)
	}
}

func TestAccountChangeClosesTheSocket(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	send(ctx, t, conn, batch(2, identityEvent("h-2", "Other", "Varietyz", "Owner")))
	if frame := readFlat(ctx, t, conn); frame["reason"] != constants.ReasonAccountChanged {
		t.Fatalf("an account change was answered with %v", frame)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("an account change left the socket open: %v", err)
	}
}

func TestStaleIdentityAsksToReidentify(t *testing.T) {
	cfg := testConfig()
	cfg.Freshness = 20 * time.Millisecond
	h := newHarness(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	time.Sleep(40 * time.Millisecond)
	send(ctx, t, conn, batch(2, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeReidentify {
		t.Fatalf("telemetry on a stale identity was answered with %v, want reidentify", frame)
	}
}

func TestTelemetryBeforeIdentityIsRefused(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, batch(1, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	if frame := readFlat(ctx, t, conn); frame["reason"] != constants.ReasonAuthRequired {
		t.Fatalf("telemetry before identity was answered with %v", frame)
	}
}

func answers(out chan types.Frame) []string {
	var found []string
	for {
		select {
		case frame := <-out:
			switch frame.Type {
			case constants.TypeAck:
				found = append(found, fmt.Sprintf("ack %s", frame.Fields[constants.FieldSeq]))
			case constants.TypeRefused:
				var resend string
				_ = json.Unmarshal(frame.Fields[constants.FieldResend], &resend)
				found = append(found, fmt.Sprintf("refused %s %s", frame.Fields[constants.FieldSeq], resend))
			}
		default:
			return found
		}
	}
}

func batchOf(events int, seq int64, origin int64) []byte {
	list := make([]any, events)
	for i := range list {
		list[i] = map[string]any{"type": "xp_gained", "xp": i}
	}
	data, err := json.Marshal(map[string]any{"type": "batch", "seq": seq, "tick": 1, "run": "run-1", "origin": origin, "events": list})
	if err != nil {
		panic(fmt.Sprintf("batch of %d: %v", events, err))
	}
	return data
}

func limitedListener(sink Sink, burst float64) *SocketListener {
	return NewSocketListener(SocketConfig{Freshness: time.Minute, AuthedBurst: burst}, registries.NewSessions(), sink, noopCounters{}, noopCounters{}, Consents{})
}

func TestABatchPastTheRateIsRefusedWholeAndItsResendIsForwardedOnce(t *testing.T) {
	now := time.Now()
	sink := &countingSink{}
	l := limitedListener(sink, 100)
	sess := identifiedSession(now)
	sess.Bucket = throttling.NewBucket(4, 0, now)

	l.consume(nil, sess, batchOf(10, 1, 1))
	l.consume(nil, sess, batchOf(10, 2, 2))
	if got := answers(sess.Out); !slices.Equal(got, []string{"ack 1", "refused 2 pause"}) || sink.forwarded != 10 {
		t.Fatalf("two batches of 10 events on 4 tokens were answered %v with %d events forwarded, want the first whole and the second refused", got, sink.forwarded)
	}

	sess.Bucket = throttling.NewBucket(4, 0, now)
	l.consume(nil, sess, batchOf(10, 3, 3))
	if got := answers(sess.Out); !slices.Equal(got, []string{"ack 3"}) || sink.forwarded != 20 {
		t.Fatalf("the resend was answered %v with %d events forwarded in all, want its ack and 20", got, sink.forwarded)
	}
}

func TestABatchWhoseEventsNoTokenPaysIsRefusedAndKeepsItsOriginOpen(t *testing.T) {
	now := time.Now()
	sink := &countingSink{}
	l := limitedListener(sink, 100)
	sess := identifiedSession(now)
	sess.Bucket = throttling.NewBucket(1, 0, now)

	l.consume(nil, sess, batchOf(2, 1, 1))
	sess.Bucket = throttling.NewBucket(4, 0, now)
	l.consume(nil, sess, batchOf(2, 2, 1))
	if got := answers(sess.Out); !slices.Equal(got, []string{"refused 1 pause", "ack 2"}) || sink.forwarded != 2 {
		t.Fatalf("a batch refused after its frame was paid was answered %v with %d events forwarded, want its resend taken once", got, sink.forwarded)
	}
}

func TestABatchOverTheBurstIsRefusedForGood(t *testing.T) {
	now := time.Now()
	sink := &countingSink{}
	sess := identifiedSession(now)

	limitedListener(sink, 100).consume(nil, sess, batchOf(101, 1, 1))
	if got := answers(sess.Out); !slices.Equal(got, []string{"refused 1 never"}) || sink.forwarded != 0 {
		t.Fatalf("a batch over the burst was answered %v with %d events forwarded, want a refusal for good", got, sink.forwarded)
	}
}

func TestEachRefusedConditionNamesItsResend(t *testing.T) {
	now := time.Now()
	for name, want := range map[string]struct {
		alter  func(*state.Session)
		resend string
	}{
		"unidentified": {func(s *state.Session) {
			*s = state.Session{Bucket: s.Bucket, Snapshots: s.Snapshots, Out: s.Out}
		}, constants.ResendIdentity},
		"stale":      {func(s *state.Session) { s.Identity.ObservedAt = now.Add(-time.Hour).UnixMilli() }, constants.ResendIdentity},
		"logged out": {func(s *state.Session) { s.Identity.LoggedIn = false }, constants.ResendNever},
		"no clan":    {func(s *state.Session) { s.SetClan("", false) }, constants.ResendNever},
	} {
		sink := &countingSink{}
		sess := identifiedSession(now)
		want.alter(sess)

		limitedListener(sink, 100).consume(nil, sess, batchOf(1, 1, 1))
		if got := answers(sess.Out); !slices.Equal(got, []string{"refused 1 " + want.resend}) || sink.forwarded != 0 {
			t.Errorf("%s: answered %v with %d events forwarded, want a refusal with %s", name, got, sink.forwarded, want.resend)
		}
	}
}

func TestARefusalToResendThatFindsNoRoomEndsTheSocket(t *testing.T) {
	now := time.Now()
	for name, given := range map[string]struct {
		room   int
		events int
		ended  bool
	}{
		"a pause with no room":   {0, 2, true},
		"a pause with room":      {1, 2, false},
		"for good, with no room": {0, 101, false},
	} {
		ended := false
		sess := identifiedSession(now)
		sess.Bucket = throttling.NewBucket(1, 0, now)
		sess.Out = make(chan types.Frame, given.room)
		sess.End = func() { ended = true }

		limitedListener(&countingSink{}, 100).consume(nil, sess, batchOf(given.events, 1, 1))
		if ended != given.ended {
			t.Errorf("%s: the socket ended is %v, want %v", name, ended, given.ended)
		}
	}
}

func TestAThrottledSocketWithNoIdentityIsToldOfTheRateAlone(t *testing.T) {
	now := time.Now()
	sess := &state.Session{Bucket: throttling.NewBucket(0, 0, now), Out: make(chan types.Frame, 4)}

	limitedListener(&countingSink{}, 100).consume(nil, sess, batchOf(1, 1, 1))
	if frame := <-sess.Out; frame.Type != constants.TypeError {
		t.Fatalf("a throttled socket with no identity was answered %v, want the rate error", frame)
	}
}
