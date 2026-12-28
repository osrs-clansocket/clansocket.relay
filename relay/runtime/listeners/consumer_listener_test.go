package listeners

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

func streamCounters() *counters.Subscriber {
	return counters.NewSubscriber(signals.NewPulse())
}

func newListener(authority *policies.GrantAuthority, subscribers *registries.Subscribers) *ConsumerListener {
	return NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second}, authority, state.NewRevocations(), subscribers, streamCounters())
}

func serve(t *testing.T, l *ConsumerListener) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /v1/clans/{clanId}/stream", l)
	mux.Handle("GET /v1/players/{accountHash}/stream", l)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func dial(ctx context.Context, t *testing.T, base, key string) *websocket.Conn {
	t.Helper()
	path := "/v1/clans/" + key
	if account, isPlayers := strings.CutPrefix(key, "PLAYER"); isPlayers {
		path = "/v1/players/" + account
	}
	url := "ws" + strings.TrimPrefix(base, "http") + path + "/stream"
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("the stream could not be opened: %v", err)
	}
	return conn
}

func writeJSON(ctx context.Context, t *testing.T, conn *websocket.Conn, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("could not marshal the message: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("could not send the message: %v", err)
	}
}

func readFrame(ctx context.Context, t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("the socket received nothing: %v", err)
	}
	var frame map[string]any
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("the delivered bytes are not a json frame: %v", err)
	}
	return frame
}

func subscribed(t *testing.T, listening func(*policies.GrantAuthority, *registries.Subscribers) *ConsumerListener) (context.Context, *websocket.Conn, *registries.Subscribers) {
	t.Helper()
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, listening(authority, subscribers))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return ctx, conn, subscribers
}

func beating(tally *counters.Subscriber, pong time.Duration) func(*policies.GrantAuthority, *registries.Subscribers) *ConsumerListener {
	return func(authority *policies.GrantAuthority, subscribers *registries.Subscribers) *ConsumerListener {
		return heartbeatListener(authority, subscribers, tally, pong)
	}
}

func TestSubscriberAuthenticatesAndReceivesEvents(t *testing.T) {
	ctx, conn, subscribers := subscribed(t, newListener)
	waitFor(t, func() bool { return subscribers.Count() == 1 })
	subscribers.Forward(types.Tagged{ClanID: "clan-1", AccountHash: "h-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})

	event := readFrame(ctx, t, conn)
	if event["type"] != "event" || event["event"] != "telemetry" || event["accountHash"] != "h-1" {
		t.Fatalf("the subscriber received %v, want a telemetry event frame from h-1", event)
	}
}

func TestAnApprovalThePlayerEndedServesNothingAfterARestart(t *testing.T) {
	authority := fixtures.Authority(t)
	player := rules.PlayerKey("benchhash")
	subscribers := registries.NewSubscribers()
	restarted := serve(t, newListener(authority, subscribers))
	open := func() (string, *websocket.Conn) {
		key, private := fixtures.Consumer(t)
		grant := fixtures.Grant(authority, key, player)
		conn := subscribeOK(t.Context(), t, restarted.URL, player, grant, private)
		t.Cleanup(func() { _ = conn.CloseNow() })
		return policies.GrantID(grant), conn
	}
	kept, keeps := open()
	ended, waits := open()
	waitFor(t, func() bool { return subscribers.Count() == 2 })

	l := playerListener(subscribers, nil)
	sess := identifiedSession(time.Now())
	l.consume(nil, sess, frameOf(t, map[string]any{"type": constants.TypePlayerGrants, constants.FieldGrantIDs: []string{kept}}))
	l.consume(nil, sess, frameOf(t, batch(1, map[string]any{"type": "xp_gained"})))
	subscribers.Forward(types.Tagged{ClanID: player, EventType: "marker", Body: json.RawMessage(`{"x":1}`), Grants: map[string]bool{ended: true}})

	if event := readFrame(t.Context(), t, keeps); event["event"] != "xp_gained" {
		t.Errorf("the approval on the player's list received %v, want the event", event)
	}
	if event := readFrame(t.Context(), t, waits); event["event"] != "marker" {
		t.Errorf("the approval the player ended received %v", event)
	}
}

func TestStreamCountsItsLifecycle(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	tally := streamCounters()
	srv := serve(t, NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second}, authority, state.NewRevocations(), subscribers, tally))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	waitFor(t, func() bool { return subscribers.Census().Consumers == 1 })
	subscribers.Forward(types.Tagged{ClanID: "clan-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})
	readFrame(ctx, t, conn)
	_ = conn.Close(websocket.StatusNormalClosure, "")

	bad := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = bad.CloseNow() }()
	writeJSON(ctx, t, bad, map[string]any{"type": "auth", "grant": "not-a-real-grant"})
	readFrame(ctx, t, bad)
	_, _, _ = bad.Read(ctx)

	waitFor(t, func() bool { return len(tally.Read(time.Now().Unix()).Disconnects) == 2 })
	r := tally.Read(time.Now().Unix() + 1)
	if r.Connections != 2 || r.Authenticated != 1 || r.EventsDelivered != 1 {
		t.Fatalf("the stream counted %+v, want 2 connections, 1 authenticated, 1 delivered", r)
	}
	if r.AuthFailures["invalid-grant"] != 1 || r.Disconnects["auth_failed"] != 1 || r.Disconnects["client_closed"] != 1 {
		t.Fatalf("the stream counted failures %v and disconnects %v", r.AuthFailures, r.Disconnects)
	}
	if r.BytesIn == 0 || r.BytesOut == 0 {
		t.Fatalf("the stream counted %d bytes in and %d out, want both above 0", r.BytesIn, r.BytesOut)
	}
}

func heartbeatListener(authority *policies.GrantAuthority, subscribers *registries.Subscribers, tally *counters.Subscriber, pong time.Duration) *ConsumerListener {
	return NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second, PingInterval: 20 * time.Millisecond, PongTimeout: pong}, authority, state.NewRevocations(), subscribers, tally)
}

func TestPingControlFramesAreAnswered(t *testing.T) {
	tally := streamCounters()
	ctx, conn, _ := subscribed(t, beating(tally, time.Second))
	_ = conn.CloseRead(ctx)

	waitFor(t, func() bool { return tally.Read(time.Now().Unix()).PingP50Ms != nil })
}

func TestAnsweringClientStaysOpen(t *testing.T) {
	ctx, conn, subscribers := subscribed(t, beating(streamCounters(), 60*time.Millisecond))
	waitFor(t, func() bool { return subscribers.Count() == 1 })

	go func() {
		time.Sleep(250 * time.Millisecond)
		subscribers.Forward(types.Tagged{ClanID: "clan-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})
	}()
	if event := readFrame(ctx, t, conn); event["event"] != "telemetry" {
		t.Fatalf("a client answering every ping received %v, want the telemetry event", event)
	}
}

func TestSilentPeerClosesOnPongTimeout(t *testing.T) {
	tally := streamCounters()
	ctx, conn, _ := subscribed(t, beating(tally, 60*time.Millisecond))

	time.Sleep(250 * time.Millisecond)
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if got := websocket.CloseStatus(err); got != constants.ClosePongTimeout {
				t.Fatalf("the connection closed with %v, want the pong-timeout code %v", got, constants.ClosePongTimeout)
			}
			break
		}
	}
	waitFor(t, func() bool {
		return tally.Read(time.Now().Unix()).Disconnects[string(constants.CausePongTimeout)] == 1
	})
}

func TestDroppedPeerIsNotCountedAsPongTimeout(t *testing.T) {
	tally := streamCounters()
	_, conn, _ := subscribed(t, beating(tally, time.Second))
	time.Sleep(60 * time.Millisecond)
	_ = conn.CloseNow()

	waitFor(t, func() bool { return len(tally.Read(time.Now().Unix()).Disconnects) == 1 })
	if got := tally.Read(time.Now().Unix()).Disconnects; got[string(constants.CausePongTimeout)] != 0 {
		t.Fatalf("a dropped peer with a ping in flight was counted as %v, want no pong timeout", got)
	}
}

func TestRuntimeControlFramesKeepTheStreamAlive(t *testing.T) {
	ctx, conn, subscribers := subscribed(t, newListener)
	waitFor(t, func() bool { return subscribers.Count() == 1 })

	writeJSON(ctx, t, conn, map[string]any{"type": "subscribe", "events": []string{"telemetry"}})
	subscribers.Forward(types.Tagged{ClanID: "clan-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})
	if event := readFrame(ctx, t, conn); event["event"] != "telemetry" {
		t.Fatalf("after a runtime subscribe the granted event did not arrive: %v", event)
	}
}
