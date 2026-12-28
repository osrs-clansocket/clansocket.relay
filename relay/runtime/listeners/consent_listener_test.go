package listeners

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/types"
)

type claimCall struct {
	id        int64
	clan      string
	confirmer types.Confirmer
}

type fakeClaimSink struct {
	mu    sync.Mutex
	calls []claimCall
}

func (f *fakeClaimSink) Complete(id int64, respondingClan string, confirmer types.Confirmer, _ time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, claimCall{id: id, clan: respondingClan, confirmer: confirmer})
	return true
}

func (f *fakeClaimSink) CompletePlayer(id int64, confirmer types.Confirmer, _ time.Time) (types.PlayerGrant, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, claimCall{id: id, confirmer: confirmer})
	return types.PlayerGrant{ID: "grant-new", RequestingName: "A Site", ExpiresAt: 99}, true
}

func (f *fakeClaimSink) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type verifyCall struct {
	id          int64
	clan        string
	rsn         string
	accountHash string
}

type fakeVerifySink struct {
	mu    sync.Mutex
	calls []verifyCall
}

func (f *fakeVerifySink) Complete(id int64, respondingClan, rsn, accountHash string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, verifyCall{id: id, clan: respondingClan, rsn: rsn, accountHash: accountHash})
	return true
}

func (f *fakeVerifySink) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type dataCall struct {
	id          int64
	clan        string
	accountHash string
	action      string
	switchName  string
	event       string
}

type fakeDataSink struct {
	mu        sync.Mutex
	responses []dataCall
	items     []dataCall
	gone      []string
}

func (f *fakeDataSink) Respond(id int64, clanID, accountHash, action string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses = append(f.responses, dataCall{id: id, clan: clanID, accountHash: accountHash, action: action})
	return true
}

func (f *fakeDataSink) Collect(id int64, clanID, accountHash, switchName string, event json.RawMessage) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, dataCall{id: id, clan: clanID, accountHash: accountHash, switchName: switchName, event: string(event)})
	return true
}

func (f *fakeDataSink) Gone(accountHash string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gone = append(f.gone, accountHash)
}

func (f *fakeDataSink) counts() (int, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.responses), len(f.items), len(f.gone)
}

func firstOf[T any](mu *sync.Mutex, held *[]T) T {
	mu.Lock()
	defer mu.Unlock()
	return (*held)[0]
}

func TestEveryPluginSendIsHandled(t *testing.T) {
	checks := map[string]func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn){
		constants.TypeHello: func(context.Context, *testing.T, *harness, *websocket.Conn) {},
		constants.TypeBatch: func(context.Context, *testing.T, *harness, *websocket.Conn) {},
		constants.TypeClaimResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "claim_consent_response", "requestId": 7, "action": "confirm", "clanProof": map[string]any{"roster": []string{"Bane"}}})
			waitFor(t, func() bool { return h.claims.count() == 1 })
			call := firstOf(&h.claims.mu, &h.claims.calls)
			if call.id != 7 || call.clan != "varietyz" || call.confirmer.RSN != "Bane" || call.confirmer.ClanRank != "Owner" || string(call.confirmer.ClanProof) != `{"roster":["Bane"]}` {
				t.Fatalf("the claim response reached the notary as %+v", call)
			}
		},
		constants.TypeRSNVerifyResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "rsn_verify_response", "requestId": 11, "action": "confirm", "clanProof": nil})
			waitFor(t, func() bool { return h.verifies.count() == 1 })
			if call := firstOf(&h.verifies.mu, &h.verifies.calls); call.id != 11 || call.rsn != "Bane" || call.accountHash != "h-1" {
				t.Fatalf("the verify response reached the verifier as %+v", call)
			}
		},
		constants.TypePlayerConsentResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "player_consent_response", "requestId": 9, "action": "confirm"})
			waitFor(t, func() bool { return h.claims.count() == 1 })
			if call := firstOf(&h.claims.mu, &h.claims.calls); call.id != 9 || call.confirmer.AccountHash != "h-1" {
				t.Fatalf("the player's answer reached the notary as %+v", call)
			}
		},
		constants.TypePlayerGrants: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "player_grants", "grantIds": []string{"g"}})
			send(ctx, t, conn, batch(2, map[string]any{"type": "xp_gained"}))
			waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 2 })
		},
		constants.TypeClanConfigReq: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "clan_config_request"})
			waitFor(t, func() bool { return h.sink.types()[constants.TypeClanConfigReq] == 1 })
		},
		constants.TypeDataRequestResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "data_request_response", "requestId": 5, "action": "confirm"})
			waitFor(t, func() bool { n, _, _ := h.data.counts(); return n == 1 })
			if call := firstOf(&h.data.mu, &h.data.responses); call.id != 5 || call.clan != "varietyz" || call.accountHash != "h-1" || call.action != "confirm" {
				t.Fatalf("the data request response reached the registry as %+v", call)
			}
		},
		constants.TypeDataRequestItems: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "data_request_items", "requestId": 5, "items": []map[string]any{{"switch": "streamBank", "event": map[string]any{"type": "bank_open", "items": []int{}}}}})
			waitFor(t, func() bool { _, n, _ := h.data.counts(); return n == 1 })
			if call := firstOf(&h.data.mu, &h.data.items); call.id != 5 || call.accountHash != "h-1" || call.switchName != "streamBank" || !strings.Contains(call.event, `"bank_open"`) {
				t.Fatalf("the data request item reached the registry as %+v", call)
			}
			if h.sink.types()["bank_open"] != 0 {
				t.Fatal("a data request item reached the clan stream")
			}
		},
	}

	for _, frame := range readPluginWire(t).Sends {
		check, ok := checks[frame.Type]
		if !ok {
			t.Errorf("the plugin sends %q and the relay has no handling test for it", frame.Type)
			continue
		}
		t.Run(frame.Type, func(t *testing.T) {
			h := newHarness(t, testConfig())
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn := h.dial(ctx, t)
			authenticate(ctx, t, conn)
			check(ctx, t, h, conn)
		})
	}
}

func TestLogoutEndsTheMembersDataRequest(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	send(ctx, t, conn, batch(2, map[string]any{"type": "login_state", "state": constants.StateLoginScreen}))
	waitFor(t, func() bool { _, _, n := h.data.counts(); return n == 1 })
	if gone := firstOf(&h.data.mu, &h.data.gone); gone != "h-1" {
		t.Fatalf("the logout ended the data request of %q, want h-1", gone)
	}
}
