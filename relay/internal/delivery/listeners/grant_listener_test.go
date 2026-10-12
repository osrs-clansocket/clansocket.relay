package listeners

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/delivery/registries"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
)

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
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	subscribers := registries.NewSubscribers()
	revocations := identitystores.NewRevocations()

	mux := http.NewServeMux()
	commands := commandCounters()
	mux.Handle("GET /v1/clans/{clanId}/stream", New(Config{Buffer: 16, ReadLimit: 1 << 16, AuthTimeout: time.Second}, authority, revocations, subscribers, streamCounters()))
	mux.Handle("POST /v1/clans/{clanId}/revoke", NewRevokes(authority, revocations, subscribers, commands))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	grant := grantFor(authority, consumerKey, "clan-1")
	conn := subscribeOK(ctx, t, srv.URL, "clan-1", grant, consumerPriv)
	defer func() { _ = conn.CloseNow() }()
	waitFor(t, func() bool { return subscribers.Count() == 1 })

	resp := signedRevoke(ctx, t, srv.URL, "clan-1", grant, consumerPriv)
	drain(resp)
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
