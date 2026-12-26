package endpoints

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

func pluginSession(sessions *registries.Sessions, clan string) *state.Session {
	sess := &state.Session{ID: "plugin-1", Out: make(chan types.Frame, 4)}
	sess.SetClan(clan, true)
	sessions.Open(sess)
	return sess
}

func serveCommands(t *testing.T, c *Commands) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("POST /v1/clans/{clanId}/commands", c)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func signedCommand(ctx context.Context, t *testing.T, base, clan, grant string, priv ed25519.PrivateKey, timestamp int64, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/clans/"+clan+"/commands", strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	fixtures.Sign(req, grant, priv, timestamp, body)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the command request failed: %v", err)
	}
	return resp
}

func TestGrantHolderCommandReachesThePlugin(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	sessions := registries.NewSessions()
	sess := pluginSession(sessions, "clan-1")

	tally := counters.NewCommand(signals.NewPulse())
	srv := serveCommands(t, NewCommands(authority, state.NewRevocations(), sessions, tally))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	grant := fixtures.Grant(authority, consumerKey, "clan-1")
	resp := signedCommand(ctx, t, srv.URL, "clan-1", grant, consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{"message":"hi clan"}}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the command returned %d, want 200", resp.StatusCode)
	}
	select {
	case frame := <-sess.Out:
		if frame.Type != "broadcast" {
			t.Fatalf("the plugin received a %q frame, want broadcast", frame.Type)
		}
	default:
		t.Fatal("the plugin session received no command frame")
	}
	if reading := tally.Read(); reading.ByType["broadcast"] != 1 || reading.FramesSent != 1 {
		t.Fatalf("the command counted %+v, want one broadcast and one frame", reading)
	}
}

func TestAccountCommandReachesOnlyThatAccount(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	sessions := registries.NewSessions()
	target := &state.Session{ID: "plugin-a", Out: make(chan types.Frame, 4)}
	target.SetClan("clan-1", true)
	target.SetAccount("hash-a", "Alpha")
	other := &state.Session{ID: "plugin-b", Out: make(chan types.Frame, 4)}
	other.SetClan("clan-1", true)
	other.SetAccount("hash-b", "Bravo")
	sessions.Open(target)
	sessions.Open(other)

	srv := serveCommands(t, NewCommands(authority, state.NewRevocations(), sessions, counters.NewCommand(signals.NewPulse())))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{"message":"hi"},"accountHash":"hash-a"}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the account command returned %d, want 200", resp.StatusCode)
	}
	if len(target.Out) != 1 || len(other.Out) != 0 {
		t.Fatalf("the account command reached %d frames on the target and %d on another member, want 1 and 0", len(target.Out), len(other.Out))
	}
}

func TestRevokedGrantCommandIsUnauthorized(t *testing.T) {
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	sessions := registries.NewSessions()
	sess := pluginSession(sessions, "clan-1")
	revocations := state.NewRevocations()
	grant := fixtures.Grant(authority, consumerKey, "clan-1")
	revocations.Revoke(policies.GrantID(grant), time.Now().Add(time.Hour).UnixMilli(), time.Now())

	srv := serveCommands(t, NewCommands(authority, revocations, sessions, counters.NewCommand(signals.NewPulse())))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", grant, consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{}}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusUnauthorized || len(sess.Out) != 0 {
		t.Fatalf("a revoked grant got %d and delivered %d frames, want 401 and none", resp.StatusCode, len(sess.Out))
	}
}

func granted(t *testing.T) (ctx context.Context, base, grant string, priv ed25519.PrivateKey) {
	t.Helper()
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	sessions := registries.NewSessions()
	pluginSession(sessions, "clan-1")
	srv := serveCommands(t, NewCommands(authority, state.NewRevocations(), sessions, counters.NewCommand(signals.NewPulse())))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx, srv.URL, fixtures.Grant(authority, consumerKey, "clan-1"), consumerPriv
}

func TestUnknownCommandIsRejected(t *testing.T) {
	ctx, base, grant, priv := granted(t)
	resp := signedCommand(ctx, t, base, "clan-1", grant, priv, time.Now().UnixMilli(), `{"type":"delete_everything","payload":{}}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a command outside the plugin vocabulary got %d, want 400", resp.StatusCode)
	}
}

func TestCommandWithNoGrantIsUnauthorized(t *testing.T) {
	ctx, base, _, _ := granted(t)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/clans/clan-1/commands", strings.NewReader(`{"type":"broadcast","payload":{}}`))
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a command with no grant got %d, want 401", resp.StatusCode)
	}
}

func TestCommandWithWrongSignatureIsUnauthorized(t *testing.T) {
	ctx, base, grant, _ := granted(t)
	_, wrongPriv := fixtures.Consumer(t)
	resp := signedCommand(ctx, t, base, "clan-1", grant, wrongPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{}}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a command signed with the wrong key got %d, want 401", resp.StatusCode)
	}
}

func TestStaleCommandTimestampIsRejected(t *testing.T) {
	ctx, base, grant, priv := granted(t)
	stale := time.Now().Add(-time.Hour).UnixMilli()
	resp := signedCommand(ctx, t, base, "clan-1", grant, priv, stale, `{"type":"broadcast","payload":{}}`)
	defer fixtures.Drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a stale-timestamped command got %d, want 401", resp.StatusCode)
	}
}
