package listeners

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/runtime/counters"
	"relay/runtime/endpoints"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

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

func signedRevoke(ctx context.Context, t *testing.T, base, clan, grant string, priv ed25519.PrivateKey) *http.Response {
	t.Helper()
	body := "{}"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/clans/"+clan+"/revoke", strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build the revoke request: %v", err)
	}
	fixtures.Sign(req, grant, priv, time.Now().UnixMilli(), body)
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
	commands := counters.NewCommand(signals.NewPulse())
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
