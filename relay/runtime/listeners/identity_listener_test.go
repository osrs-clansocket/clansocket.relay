package listeners

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/types"
	"relay/runtime/registries"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

func identityEvent(accountHash, rsn, clan, rank string) map[string]any {
	return map[string]any{"type": "identity", "rsn": rsn, "accountHash": accountHash, "clanName": clan, "clanRank": rank, "world": 301, "worldTypes": []string{}}
}

func batch(seq int, events ...map[string]any) map[string]any {
	return map[string]any{"type": "batch", "seq": seq, "tick": seq, "events": events}
}

func authenticate(ctx context.Context, t *testing.T, conn *websocket.Conn) {
	t.Helper()
	send(ctx, t, conn, map[string]any{"type": "hello", "protocolVersion": constants.ProtocolVersion, "token": nil})
	if welcome := readFlat(ctx, t, conn); welcome["type"] != constants.TypeWelcome || welcome["sessionId"] == nil {
		t.Fatalf("hello was answered with %v, want a welcome carrying a top-level sessionId", welcome)
	}
	send(ctx, t, conn, batch(1, identityEvent("h-1", "Bane", "Varietyz", "Owner"), map[string]any{"type": "login_state", "state": "LOGGED_IN"}))
	identified, acknowledged := false, false
	for !identified || !acknowledged {
		frame := readFlat(ctx, t, conn)
		switch {
		case frame["type"] == constants.TypeIdentityOK && !identified:
			identified = true
		case frame["type"] == constants.TypeAck && frame["seq"] == float64(1) && !acknowledged:
			acknowledged = true
		default:
			t.Fatalf("the identity batch was answered with %v, want identity_ok and the ack of batch 1", frame)
		}
	}
}

func identify(ctx context.Context, t *testing.T, conn *websocket.Conn, run string) map[string]any {
	t.Helper()
	frame := batch(1, identityEvent("h-1", "Bane", "Varietyz", "Owner"))
	frame["run"] = run
	send(ctx, t, conn, frame)
	return readFlat(ctx, t, conn)
}

func TestASocketTakesThePlaceOfAnOlderOneOfItsOwnRunAlone(t *testing.T) {
	cfg := testConfig()
	cfg.SocketsPerHash = 1
	h := newHarness(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first := h.dial(ctx, t)
	if frame := identify(ctx, t, first, "run-1"); frame["type"] != constants.TypeIdentityOK {
		t.Fatalf("the first socket was answered with %v, want identity_ok", frame)
	}
	second := h.dial(ctx, t)
	if frame := identify(ctx, t, second, "run-1"); frame["type"] != constants.TypeIdentityOK {
		t.Fatalf("a socket of the same run was answered with %v, want identity_ok", frame)
	}
	waitFor(t, func() bool { return h.sessions.Count() == 1 })

	for _, run := range []string{"run-2", ""} {
		other := h.dial(ctx, t)
		if frame := identify(ctx, t, other, run); frame["type"] != constants.TypeRefused || frame["resend"] != constants.ResendIdentity {
			t.Fatalf("a socket of run %q was answered with %v, want a refusal that waits for an identity", run, frame)
		}
	}
	if frame := readFlat(ctx, t, second); frame["type"] != constants.TypeAck {
		t.Fatalf("the live socket read %v after the refused ones, want its ack", frame)
	}

	_ = second.CloseNow()
	waitFor(t, func() bool { return h.sessions.Count() == 2 })
	freed := h.dial(ctx, t)
	if frame := identify(ctx, t, freed, "run-2"); frame["type"] != constants.TypeIdentityOK {
		t.Fatalf("the freed place was answered with %v, want identity_ok", frame)
	}
}

func TestAPluginOfTheFirstReleaseIsServedOverALogoutOnOneSocket(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	identity := identityEvent("h-1", "Bane", "Varietyz", "Owner")
	identity["pluginVersion"], identity["schemaVersion"] = "1.0.0", 1
	xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": 10, "delta": 10}

	send(ctx, t, conn, map[string]any{"type": constants.TypeHello, "protocolVersion": 1, "token": nil})
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeWelcome {
		t.Fatalf("the hello was answered with %v, want a welcome", frame)
	}
	send(ctx, t, conn, batch(1, identity))
	send(ctx, t, conn, batch(2, xp))
	send(ctx, t, conn, batch(3, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 2 })

	send(ctx, t, conn, batch(1, identity))
	send(ctx, t, conn, batch(2, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 3 })
	if got := h.sink.types()[constants.TypeIdentity]; got != 2 {
		t.Errorf("the clan stream received %d identities, want one of each login", got)
	}
}

func TestASessionThatYieldedItsPlaceTakesNoIdentityAgain(t *testing.T) {
	now := time.Now()
	l := limitedListener(&countingSink{}, 100)
	sess := &state.Session{Bucket: throttling.NewBucket(10, 0, now), Out: make(chan types.Frame, 8)}
	sess.SetAccount("h-1", "Bane")
	sess.SetRun("run-1")
	sess.MarkAuthenticated()

	if sess.Yield("h-1", "") || sess.Yield("h-1", "run-2") || sess.Yield("h-2", "run-1") {
		t.Fatal("a session yielded to another account, another run or none")
	}
	if !sess.Yield("h-1", "run-1") || sess.Yield("h-1", "run-1") {
		t.Fatal("a session did not yield its place exactly once")
	}
	if left := sess.Leave(); left != "" {
		t.Fatalf("a session that yielded its place left %q, want no account to release", left)
	}

	l.consume(nil, sess, []byte(`{"type":"batch","seq":2,"run":"run-1","tick":1,"events":[{"type":"identity","rsn":"Bane","accountHash":"h-1"}]}`))
	if got := answers(sess.Out); !slices.Equal(got, []string{"refused 2 identity"}) {
		t.Fatalf("a yielded session's identity was answered %v, want a refusal", got)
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
