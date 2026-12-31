package endpoints

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/coordinators"
	"relay/runtime/counters"
	"relay/runtime/fixtures"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

const playerAccount = "7"

type playerFixture struct {
	url       string
	authority *policies.GrantAuthority
	notary    *coordinators.Notary
	sessions  *registries.Sessions
	key       ed25519.PublicKey
	priv      ed25519.PrivateKey
}

func newPlayerFixture(t *testing.T, wait time.Duration) *playerFixture {
	t.Helper()
	f := &playerFixture{authority: fixtures.Authority(t), sessions: registries.NewSessions()}
	f.key, f.priv = fixtures.Consumer(t)
	f.notary = coordinators.NewNotary(f.authority, time.Hour)
	mux := http.NewServeMux()
	mux.Handle("POST /v1/players/claim", NewPlayerClaims(ClaimConfig{Wait: wait}, f.notary, f.sessions, testPrompts()))
	mux.Handle("POST /v1/players/{accountHash}/commands", NewCommands(f.authority, state.NewRevocations(), f.sessions, counters.NewCommand(signals.NewPulse())))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *playerFixture) player(version string) *state.Session {
	sess := &state.Session{ID: "plugin-1", Out: make(chan types.Frame, 4), Snapshots: caches.NewSnapshots()}
	sess.SetAccount(playerAccount, "Bane")
	sess.SetPluginVersion(version)
	f.sessions.Open(sess)
	return sess
}

func (f *playerFixture) claim(t *testing.T, rsn string) (int, map[string]string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"consumerKey": base64.RawURLEncoding.EncodeToString(f.key), "requestingName": "A Site", "requestedRsn": rsn})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(f.url+"/v1/players/claim", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Data map[string]string `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.Data
}

func (f *playerFixture) command(t *testing.T, grant, body string) (int, int) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.url+"/v1/players/"+playerAccount+"/commands", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	fixtures.Sign(req, grant, f.priv, time.Now().UnixMilli(), body)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Data struct {
			Delivered int `json:"delivered"`
		} `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.Data.Delivered
}

func TestAPlayerWithNoClanGivesTheirOwnStream(t *testing.T) {
	f := newPlayerFixture(t, 5*time.Second)
	sess := f.player(constants.PlayerGrantPluginVersion)
	go func() {
		request := <-sess.Out
		var id int64
		if request.Type != constants.TypePlayerConsentRequest || json.Unmarshal(request.Field(constants.FieldRequestID), &id) != nil {
			return
		}
		f.notary.CompletePlayer(id, types.Confirmer{RSN: "Bane", AccountHash: playerAccount}, time.Now())
	}()

	status, answer := f.claim(t, "bane")
	if status != http.StatusOK || answer["rsn"] != "Bane" || answer["accountHash"] != playerAccount {
		t.Fatalf("the claim answered %d with %v", status, answer)
	}
	grant, ok := f.authority.Verify(answer["grant"], time.Now())
	if !ok || grant.ClanName != rules.PlayerKey(playerAccount) {
		t.Fatalf("the grant names %q and is valid: %v", grant.ClanName, ok)
	}
}

func TestAPlayersClaimIsRefusedByItsCause(t *testing.T) {
	for name, c := range map[string]struct {
		version, rsn string
		want         int
	}{
		"no name":             {constants.PlayerGrantPluginVersion, "", http.StatusBadRequest},
		"nobody by that name": {constants.PlayerGrantPluginVersion, "Other", http.StatusConflict},
		"an older plugin":     {"1.1.0", "Bane", http.StatusUpgradeRequired},
		"no answer":           {constants.PlayerGrantPluginVersion, "Bane", http.StatusGatewayTimeout},
	} {
		f := newPlayerFixture(t, 20*time.Millisecond)
		sess := f.player(c.version)
		if status, answer := f.claim(t, c.rsn); status != c.want || answer != nil {
			t.Errorf("%s answered %d with %v, want %d", name, status, answer, c.want)
		}
		if c.want != http.StatusGatewayTimeout {
			if len(sess.Out) != 0 {
				t.Errorf("%s asked the player", name)
			}
			continue
		}
		if asked, ended := <-sess.Out, <-sess.Out; asked.Type != constants.TypePlayerConsentRequest || ended.Type != constants.TypePlayerConsentCancelled {
			t.Errorf("%s sent %q and %q", name, asked.Type, ended.Type)
		}
	}
}

func TestAPlayersServiceSendsMessagesUntilTheApprovalEnds(t *testing.T) {
	const message = `{"type":"broadcast","payload":{"message":"hi"}}`
	f := newPlayerFixture(t, time.Second)
	sess := f.player(constants.PlayerGrantPluginVersion)
	grant := fixtures.Grant(f.authority, f.key, rules.PlayerKey(playerAccount))
	sess.AllowGrant(policies.GrantID(grant))

	if status, delivered := f.command(t, grant, message); status != http.StatusOK || delivered != 1 {
		t.Errorf("the message answered %d and reached %d sessions", status, delivered)
	}
	if status, _ := f.command(t, grant, `{"type":"clan_config_push","payload":{}}`); status != http.StatusBadRequest {
		t.Errorf("a clan's settings sent to a player answered %d, want 400", status)
	}
	for _, other := range []string{rules.PlayerKey("8"), playerAccount, "clan-1"} {
		if status, _ := f.command(t, fixtures.Grant(f.authority, f.key, other), message); status != http.StatusUnauthorized {
			t.Errorf("a grant for %q answered %d, want 401", other, status)
		}
	}
	sess.SetGrants(nil)
	if status, delivered := f.command(t, grant, message); status != http.StatusOK || delivered != 0 {
		t.Errorf("after the end the message answered %d and reached %d sessions", status, delivered)
	}
}
