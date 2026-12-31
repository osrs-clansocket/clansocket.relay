package listeners

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/coordinators"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/state"
)

const (
	holdWithin  = 2 * time.Second
	relayBuffer = 4096
)

var relayBounds = coordinators.Bounds{Asked: 100 * time.Millisecond, Proved: time.Second, Rested: 2 * time.Second, Answered: 2 * time.Second}

type testedRelay struct {
	connections *registries.Connections
	subscribers *registries.Subscribers
	sessions    *registries.Sessions
	revocations *state.Revocations
	ingest      *SocketListener
	subscribe   *ConsumerListener
	mux         *http.ServeMux
	startedAtMs int64
}

func newRelay(authority *policies.GrantAuthority) *testedRelay {
	r := &testedRelay{
		connections: registries.NewConnections(), subscribers: registries.NewSubscribers(),
		sessions: registries.NewSessions(), revocations: state.NewRevocations(), mux: http.NewServeMux(),
	}
	cfg := testConfig()
	cfg.Lines = r.connections
	r.ingest = NewSocketListener(cfg, r.sessions, r.subscribers, noopCounters{}, noopCounters{}, Consents{Claims: &fakeClaimSink{}, Verifies: &fakeVerifySink{}, Data: &fakeDataSink{}})
	r.subscribe = NewConsumerListener(ConsumerConfig{Buffer: relayBuffer, ReadLimit: 1 << 16, AuthTimeout: time.Second, Lines: r.connections}, authority, r.revocations, r.subscribers, streamCounters())
	r.mux.Handle("/data", r.ingest)
	r.mux.Handle("GET /v1/clans/{clanId}/stream", r.subscribe)
	return r
}

func (r *testedRelay) serve(t *testing.T, listener net.Listener) *http.Server {
	t.Helper()
	srv := &http.Server{Handler: r.mux, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func (r *testedRelay) giver(listener net.Listener) coordinators.Giver {
	return coordinators.Giver{
		Connections: r.connections, Listener: listener.(*net.TCPListener), Marks: r.ingest.Marks, Revoked: r.revocations.State, Figures: r.figures, Bounds: relayBounds,
	}
}

func (r *testedRelay) taker() coordinators.Taker {
	return coordinators.Taker{
		Session: r.ingest.Take, Subscriber: r.subscribe.Take, Marks: r.ingest.TakeMarks, Revoked: r.revocations.Take, Figures: r.takeFigures, Bounds: relayBounds,
	}
}

func (r *testedRelay) figures() types.RelayFigures {
	return types.RelayFigures{StartedAtMs: r.startedAtMs}
}

func (r *testedRelay) takeFigures(held types.RelayFigures) {
	r.startedAtMs = held.StartedAtMs
}
func onlyLine(t *testing.T, lines *registries.Connections) *registries.Line {
	t.Helper()
	waitFor(t, func() bool { return len(lines.Lines()) == 1 && lines.Proving() == 0 })
	return lines.Lines()[0]
}

func hold(t *testing.T, line *registries.Line) {
	t.Helper()
	if !line.Wire.HoldReads(holdWithin) || !line.Flushed(holdWithin) || !line.Wire.HoldWrites(holdWithin) {
		t.Fatal("the connection came to no rest")
	}
}

func give(ctx context.Context, t *testing.T, line *registries.Line, take func(*os.File, []byte) (func(context.Context), error)) {
	t.Helper()
	file, rest, err := line.Wire.File()
	if err != nil {
		t.Fatal(err)
	}
	run, err := take(file, rest)
	if err != nil {
		t.Fatal(err)
	}
	line.Wire.Give()
	go run(ctx)
}

func TestAPluginGoesOnAtTheNextRelay(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := testConfig()
	cfg.Lines = registries.NewConnections()
	h := newHarness(t, cfg)
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)
	line := onlyLine(t, cfg.Lines)

	h.sessions.Deliver("varietyz", factories.RSNVerifyRequest(1, "The Clan", "Bane", 99))
	hold(t, line)
	send(ctx, t, conn, batch(2, map[string]any{"type": "login_state", "state": "LOGGED_IN"}))

	next := testConfig()
	next.Lines = registries.NewConnections()
	sessions := registries.NewSessions()
	listener := NewSocketListener(next, sessions, &recordingSink{}, noopCounters{}, noopCounters{}, Consents{Claims: h.claims, Verifies: h.verifies, Data: h.data})
	give(ctx, t, line, func(file *os.File, rest []byte) (func(context.Context), error) {
		return listener.Take(line.Session.State(), file, rest)
	})

	if frame := readFlat(ctx, t, conn); frame["requestId"] != float64(1) {
		t.Fatalf("the request queued before the handover arrived as %v", frame)
	}
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeAck || frame["seq"] != float64(2) {
		t.Fatalf("the batch sent during the handover was answered with %v", frame)
	}
	if sessions.Deliver("varietyz", factories.RSNVerifyRequest(2, "The Clan", "Bane", 99)) != 1 {
		t.Fatal("the next relay knows no plugin of the clan")
	}
	if frame := readFlat(ctx, t, conn); frame["requestId"] != float64(2) {
		t.Fatalf("the request of the next relay arrived as %v", frame)
	}
	waitFor(t, func() bool { return h.sessions.Count() == 0 && len(cfg.Lines.Lines()) == 0 })
}

func TestAPluginGoesOnWhereNoRelayTakesIt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := testConfig()
	cfg.Lines = registries.NewConnections()
	h := newHarness(t, cfg)
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)
	line := onlyLine(t, cfg.Lines)

	hold(t, line)
	send(ctx, t, conn, batch(2, map[string]any{"type": "login_state", "state": "LOGGED_IN"}))
	line.Wire.Resume()

	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeAck || frame["seq"] != float64(2) {
		t.Fatalf("the batch sent during the failed handover was answered with %v", frame)
	}
	if h.sessions.Count() != 1 {
		t.Fatal("the running relay lost its plugin")
	}
}

func TestAConsumerReceivesEachEventOfBothRelaysInOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const each = 60
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	listening := func(subscribers *registries.Subscribers) (*ConsumerListener, *registries.Connections) {
		lines := registries.NewConnections()
		cfg := ConsumerConfig{Buffer: each, ReadLimit: 1 << 16, AuthTimeout: time.Second, Lines: lines}
		return NewConsumerListener(cfg, authority, state.NewRevocations(), subscribers, streamCounters()), lines
	}
	forward := func(subscribers *registries.Subscribers, from int) {
		for number := from; number < from+each; number++ {
			body, _ := json.Marshal(number)
			subscribers.Forward(types.Tagged{ClanID: "clan-1", AccountHash: "h-1", EventType: "telemetry", Body: body})
		}
	}

	former := registries.NewSubscribers()
	listener, lines := listening(former)
	srv := serve(t, listener)
	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()
	line := onlyLine(t, lines)

	forward(former, 0)
	hold(t, line)
	following := registries.NewSubscribers()
	next, _ := listening(following)
	give(ctx, t, line, func(file *os.File, rest []byte) (func(context.Context), error) {
		return next.Take(line.Subscriber.State(), file, rest)
	})
	forward(following, each)

	for number := range 2 * each {
		if frame := readFrame(ctx, t, conn); frame["data"] != float64(number) {
			t.Fatalf("event %d arrived as %v", number, frame)
		}
	}
	if former.Dropped()+following.Dropped() != 0 {
		t.Fatal("an event was dropped")
	}
	waitFor(t, func() bool { return former.Count() == 0 && following.Count() == 1 })
}

func TestAnOpenStreamEndsWhenItsGrantExpires(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	srv := serve(t, newListener(authority, registries.NewSubscribers()))
	ends := time.Now().Add(400 * time.Millisecond)
	grant := authority.Sign(policies.Grant{ClanName: "clan-1", ConsumerKey: consumerKey, IssuedAt: time.Now().UnixMilli(), ExpiresAt: ends.UnixMilli()})
	conn := subscribeOK(ctx, t, srv.URL, "clan-1", grant, consumerPriv)
	defer func() { _ = conn.CloseNow() }()

	_, _, err := conn.Read(ctx)
	var closed websocket.CloseError
	if !errors.As(err, &closed) || closed.Code != websocket.StatusPolicyViolation || closed.Reason != "grant expired" {
		t.Fatalf("the stream ended with %v, want a policy-violation close that names the expiry", err)
	}
	if now := time.Now(); now.Before(ends.Add(-time.Millisecond)) {
		t.Fatalf("the stream ended %v ahead of its grant", ends.Sub(now))
	}
}

func TestAnUnprovenConsumerCountsAsProving(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lines := registries.NewConnections()
	cfg := ConsumerConfig{Buffer: 1, ReadLimit: 1 << 16, AuthTimeout: time.Minute, Lines: lines}
	srv := serve(t, NewConsumerListener(cfg, fixtures.Authority(t), state.NewRevocations(), registries.NewSubscribers(), streamCounters()))
	conn := dial(ctx, t, srv.URL, "clan-1")
	waitFor(t, func() bool { return lines.Proving() == 1 && len(lines.Lines()) == 0 })
	_ = conn.CloseNow()
	waitFor(t, func() bool { return lines.Proving() == 0 && len(lines.Lines()) == 0 })
}
