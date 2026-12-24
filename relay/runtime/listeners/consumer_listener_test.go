package listeners

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/endpoints"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

func streamCounters() *counters.Subscriber {
	return counters.NewSubscriber(signals.NewPulse())
}

func commandCounters() *counters.Command {
	return counters.NewCommand(signals.NewPulse())
}

func newListener(authority *policies.GrantAuthority, subscribers *registries.Subscribers) *ConsumerListener {
	return NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second}, authority, state.NewRevocations(), subscribers, streamCounters())
}

func serve(t *testing.T, l *ConsumerListener) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /v1/clans/{clanId}/stream", l)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func dial(ctx context.Context, t *testing.T, base, clan string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(base, "http") + "/v1/clans/" + clan + "/stream"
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

func subscribeOK(ctx context.Context, t *testing.T, base, clan, grant string, priv ed25519.PrivateKey) *websocket.Conn {
	t.Helper()
	conn := dial(ctx, t, base, clan)
	writeJSON(ctx, t, conn, map[string]any{"type": "auth", "grant": grant})

	challenge := readFrame(ctx, t, conn)
	if challenge["type"] != "challenge" {
		t.Fatalf("the handshake replied %v, want a challenge", challenge["type"])
	}
	nonce, _ := challenge["nonce"].(string)
	sig := ed25519.Sign(priv, []byte(nonce))
	writeJSON(ctx, t, conn, map[string]any{"type": "proof", "signature": base64.RawURLEncoding.EncodeToString(sig)})

	if ok := readFrame(ctx, t, conn); ok["type"] != "auth_ok" {
		t.Fatalf("the handshake replied %v, want auth_ok", ok["type"])
	}
	return conn
}

func TestSubscriberAuthenticatesAndReceivesEvents(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, newListener(authority, subscribers))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()

	waitFor(t, func() bool { return subscribers.Count() == 1 })
	subscribers.Forward(types.Tagged{ClanID: "clan-1", AccountHash: "h-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})

	event := readFrame(ctx, t, conn)
	if event["type"] != "event" || event["event"] != "telemetry" || event["accountHash"] != "h-1" {
		t.Fatalf("the subscriber received %v, want a telemetry event frame from h-1", event)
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

func TestBadGrantIsRejected(t *testing.T) {
	authority := fixtures.Authority(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, newListener(authority, subscribers))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = conn.CloseNow() }()

	writeJSON(ctx, t, conn, map[string]any{"type": "auth", "grant": "not-a-real-grant"})
	if frame := readFrame(ctx, t, conn); frame["type"] != "auth_fail" {
		t.Fatalf("a bad grant replied %v, want auth_fail", frame["type"])
	}
	if subscribers.Count() != 0 {
		t.Fatal("a failed auth left a subscription registered")
	}
}

func TestGrantForAnotherClanIsRejected(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, _ := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, newListener(authority, subscribers))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = conn.CloseNow() }()

	writeJSON(ctx, t, conn, map[string]any{"type": "auth", "grant": fixtures.Grant(authority, consumerKey, "clan-2")})
	frame := readFrame(ctx, t, conn)
	if frame["type"] != "auth_fail" || frame["reason"] != "invalid-grant" {
		t.Fatalf("a grant for another clan replied %v, want auth_fail/invalid-grant", frame)
	}
}

func TestBadPossessionProofIsRejected(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, _ := fixtures.Consumer(t)
	_, wrongPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, newListener(authority, subscribers))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = conn.CloseNow() }()

	writeJSON(ctx, t, conn, map[string]any{"type": "auth", "grant": fixtures.Grant(authority, consumerKey, "clan-1")})
	challenge := readFrame(ctx, t, conn)
	nonce, _ := challenge["nonce"].(string)

	sig := ed25519.Sign(wrongPriv, []byte(nonce))
	writeJSON(ctx, t, conn, map[string]any{"type": "proof", "signature": base64.RawURLEncoding.EncodeToString(sig)})

	frame := readFrame(ctx, t, conn)
	if frame["type"] != "auth_fail" || frame["reason"] != "invalid-proof" {
		t.Fatalf("a proof signed with the wrong key replied %v, want auth_fail/invalid-proof", frame)
	}
	if subscribers.Count() != 0 {
		t.Fatal("a failed possession proof left a subscription registered")
	}
}

func TestSilentClientIsClosedOnAuthTimeout(t *testing.T) {
	authority := fixtures.Authority(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: 50 * time.Millisecond}, authority, state.NewRevocations(), subscribers, streamCounters()))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = conn.CloseNow() }()

	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("a client that never authenticated was not closed")
	} else if got := websocket.CloseStatus(err); got != constants.CloseAuthTimeout {
		t.Fatalf("the connection closed with %v, want the auth-timeout code %v", got, constants.CloseAuthTimeout)
	}
}

func TestRuntimeControlFramesKeepTheStreamAlive(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, newListener(authority, subscribers))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()
	waitFor(t, func() bool { return subscribers.Count() == 1 })

	writeJSON(ctx, t, conn, map[string]any{"type": "subscribe", "events": []string{"telemetry"}})
	subscribers.Forward(types.Tagged{ClanID: "clan-1", EventType: "telemetry", Body: json.RawMessage(`{"x":1}`)})
	if event := readFrame(ctx, t, conn); event["event"] != "telemetry" {
		t.Fatalf("after a runtime subscribe the granted event did not arrive: %v", event)
	}
}

func heartbeatListener(authority *policies.GrantAuthority, subscribers *registries.Subscribers, tally *counters.Subscriber, pong time.Duration) *ConsumerListener {
	return NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second, PingInterval: 20 * time.Millisecond, PongTimeout: pong}, authority, state.NewRevocations(), subscribers, tally)
}

func TestPingControlFramesAreAnswered(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	tally := streamCounters()
	srv := serve(t, heartbeatListener(authority, registries.NewSubscribers(), tally, time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()
	_ = conn.CloseRead(ctx)

	waitFor(t, func() bool { return tally.Read(time.Now().Unix()).PingP50Ms != nil })
}

func TestAnsweringClientStaysOpen(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	srv := serve(t, heartbeatListener(authority, subscribers, streamCounters(), 60*time.Millisecond))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()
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
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	tally := streamCounters()
	srv := serve(t, heartbeatListener(authority, registries.NewSubscribers(), tally, 60*time.Millisecond))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	defer func() { _ = conn.CloseNow() }()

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
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	tally := streamCounters()
	srv := serve(t, heartbeatListener(authority, registries.NewSubscribers(), tally, time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn := subscribeOK(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv)
	time.Sleep(60 * time.Millisecond)
	_ = conn.CloseNow()

	waitFor(t, func() bool { return len(tally.Read(time.Now().Unix()).Disconnects) == 1 })
	if got := tally.Read(time.Now().Unix()).Disconnects; got[string(constants.CausePongTimeout)] != 0 {
		t.Fatalf("a dropped peer with a ping in flight was counted as %v, want no pong timeout", got)
	}
}

func signedRevoke(ctx context.Context, t *testing.T, base, clan, grant string, priv ed25519.PrivateKey) *http.Response {
	t.Helper()
	body := "{}"
	timestamp := time.Now().UnixMilli()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/clans/"+clan+"/revoke", strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build the revoke request: %v", err)
	}
	sig := ed25519.Sign(priv, []byte(strconv.FormatInt(timestamp, 10)+"\n"+body))
	req.Header.Set(constants.HeaderGrant, grant)
	req.Header.Set(constants.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	req.Header.Set(constants.HeaderSignature, base64.RawURLEncoding.EncodeToString(sig))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the revoke request failed: %v", err)
	}
	return resp
}

func TestRevokeEndsTheStreamAndRefusesTheGrant(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	subscribers := registries.NewSubscribers()
	revocations := state.NewRevocations()

	mux := http.NewServeMux()
	commands := commandCounters()
	mux.Handle("GET /v1/clans/{clanId}/stream", NewConsumerListener(ConsumerConfig{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second}, authority, revocations, subscribers, streamCounters()))
	mux.Handle("POST /v1/clans/{clanId}/revoke", endpoints.NewRevokes(authority, revocations, subscribers, commands))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	grant := fixtures.Grant(authority, consumerKey, "clan-1")
	conn := subscribeOK(ctx, t, srv.URL, "clan-1", grant, consumerPriv)
	defer func() { _ = conn.CloseNow() }()
	waitFor(t, func() bool { return subscribers.Count() == 1 })

	resp := signedRevoke(ctx, t, srv.URL, "clan-1", grant, consumerPriv)
	fixtures.Drain(resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the revoke returned %d, want 200", resp.StatusCode)
	}

	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("the open stream ended with %v, want a policy-violation close", err)
	}
	if got := commands.Read().StreamsRevoked; got != 1 {
		t.Fatalf("the revoke counted %d closed streams, want 1", got)
	}

	again := dial(ctx, t, srv.URL, "clan-1")
	defer func() { _ = again.CloseNow() }()
	writeJSON(ctx, t, again, map[string]any{"type": "auth", "grant": grant})
	if frame := readFrame(ctx, t, again); frame["type"] != "auth_fail" {
		t.Fatalf("a revoked grant opened a stream: %v", frame)
	}
}
