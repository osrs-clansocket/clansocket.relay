package listeners

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

func pluginSession(sessions *ingeststores.Sessions, clan string) *ingeststores.Session {
	sess := &ingeststores.Session{ID: "plugin-1", Out: make(chan types.Frame, 4)}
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
	signed := strconv.FormatInt(timestamp, 10) + "\n" + body
	sig := ed25519.Sign(priv, []byte(signed))
	req.Header.Set(constants.HeaderGrant, grant)
	req.Header.Set(constants.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	req.Header.Set(constants.HeaderSignature, base64.RawURLEncoding.EncodeToString(sig))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the command request failed: %v", err)
	}
	return resp
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func TestGrantHolderCommandReachesThePlugin(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	sess := pluginSession(sessions, "clan-1")

	tally := commandCounters()
	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, tally))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	grant := grantFor(authority, consumerKey, "clan-1")
	resp := signedCommand(ctx, t, srv.URL, "clan-1", grant, consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{"message":"hi clan"}}`)
	defer drain(resp)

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
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	target := &ingeststores.Session{ID: "plugin-a", Out: make(chan types.Frame, 4)}
	target.SetClan("clan-1", true)
	target.SetAccount("hash-a", "Alpha")
	other := &ingeststores.Session{ID: "plugin-b", Out: make(chan types.Frame, 4)}
	other.SetClan("clan-1", true)
	other.SetAccount("hash-b", "Bravo")
	sessions.Open(target)
	sessions.Open(other)

	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", grantFor(authority, consumerKey, "clan-1"), consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{"message":"hi"},"accountHash":"hash-a"}`)
	defer drain(resp)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the account command returned %d, want 200", resp.StatusCode)
	}
	if len(target.Out) != 1 || len(other.Out) != 0 {
		t.Fatalf("the account command reached %d frames on the target and %d on another member, want 1 and 0", len(target.Out), len(other.Out))
	}
}

func TestRevokedGrantCommandIsUnauthorized(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	sess := pluginSession(sessions, "clan-1")
	revocations := identitystores.NewRevocations()
	grant := grantFor(authority, consumerKey, "clan-1")
	revocations.Revoke(policies.GrantID(grant), time.Now().Add(time.Hour).UnixMilli(), time.Now())

	srv := serveCommands(t, NewCommands(authority, revocations, sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", grant, consumerPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{}}`)
	defer drain(resp)

	if resp.StatusCode != http.StatusUnauthorized || len(sess.Out) != 0 {
		t.Fatalf("a revoked grant got %d and delivered %d frames, want 401 and none", resp.StatusCode, len(sess.Out))
	}
}

func TestUnknownCommandIsRejected(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", grantFor(authority, consumerKey, "clan-1"), consumerPriv, time.Now().UnixMilli(), `{"type":"delete_everything","payload":{}}`)
	defer drain(resp)

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a command outside the plugin vocabulary got %d, want 400", resp.StatusCode)
	}
}

func TestCommandWithNoGrantIsUnauthorized(t *testing.T) {
	authority := testAuthority(t)
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/clans/clan-1/commands", strings.NewReader(`{"type":"broadcast","payload":{}}`))
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	defer drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a command with no grant got %d, want 401", resp.StatusCode)
	}
}

func TestCommandWithWrongSignatureIsUnauthorized(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	_, wrongPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := signedCommand(ctx, t, srv.URL, "clan-1", grantFor(authority, consumerKey, "clan-1"), wrongPriv, time.Now().UnixMilli(), `{"type":"broadcast","payload":{}}`)
	defer drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a command signed with the wrong key got %d, want 401", resp.StatusCode)
	}
}

func TestStaleCommandTimestampIsRejected(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, consumerPriv := testConsumer(t)
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveCommands(t, NewCommands(authority, identitystores.NewRevocations(), sessions, commandCounters()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stale := time.Now().Add(-time.Hour).UnixMilli()
	resp := signedCommand(ctx, t, srv.URL, "clan-1", grantFor(authority, consumerKey, "clan-1"), consumerPriv, stale, `{"type":"broadcast","payload":{}}`)
	defer drain(resp)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a stale-timestamped command got %d, want 401", resp.StatusCode)
	}
}
