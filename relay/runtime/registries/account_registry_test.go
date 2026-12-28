package registries

import (
	"encoding/json"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/state"
)

func playerSession(s *Sessions, id, account, rsn string, grants ...string) *state.Session {
	sess := &state.Session{ID: id, Out: make(chan types.Frame, 4), Snapshots: caches.NewSnapshots()}
	sess.SetAccount(account, rsn)
	sess.SetPluginVersion("1.2.0")
	sess.SetGrants(grants)
	s.Open(sess)
	return sess
}

func TestAPlayersKeyReachesOnlyTheSessionThatAllowsTheGrant(t *testing.T) {
	s := NewSessions()
	allows := playerSession(s, "a", "7", "Bane", "grant-1")
	other := playerSession(s, "b", "8", "Other", "grant-1")
	key := rules.PlayerKey("7")

	for name, c := range map[string]struct {
		at   Address
		want int
	}{
		"the allowed grant":             {Address{Key: key, GrantID: "grant-1"}, 1},
		"the allowed grant and account": {Address{Key: key, GrantID: "grant-1", AccountHash: "7"}, 1},
		"another account in the body":   {Address{Key: key, GrantID: "grant-1", AccountHash: "8"}, 0},
		"a grant the player ended":      {Address{Key: key, GrantID: "grant-2"}, 0},
		"no grant":                      {Address{Key: key}, 0},
	} {
		if sent := s.DeliverTo(c.at, types.Frame{Type: constants.TypeBroadcast}); sent != c.want {
			t.Errorf("%s reached %d sessions, want %d", name, sent, c.want)
		}
		if found := len(s.VersionsAt(c.at)); found != c.want {
			t.Errorf("%s names %d versions, want %d", name, found, c.want)
		}
	}
	if len(allows.Out) != 2 || len(other.Out) != 0 {
		t.Errorf("the player holds %d frames and the other one %d, want 2 and 0", len(allows.Out), len(other.Out))
	}
}

func TestAnOpenedStreamAsksItsPlayerForThePresentStateOnceAMinute(t *testing.T) {
	s := NewSessions()
	sess := playerSession(s, "a", "7", "Bane", "grant-1")
	at := Address{Key: rules.PlayerKey("7"), GrantID: "grant-1"}
	start := time.UnixMilli(1_700_000_000_000)

	for name, c := range map[string]Address{
		"a clan":                 {Key: "clan-1", GrantID: "grant-1"},
		"a grant that was ended": {Key: at.Key, GrantID: "grant-2"},
		"another player":         {Key: rules.PlayerKey("8"), GrantID: "grant-1"},
	} {
		if s.AskState(c, start) != 0 || sess.IsStateDue(start) {
			t.Errorf("the stream of %s asked the player", name)
		}
	}
	if s.AskState(at, start) != 1 || !sess.TakeRenewal() || sess.TakeRenewal() {
		t.Error("the first stream did not ask once")
	}
	if s.AskState(at, start.Add(time.Second)) != 0 {
		t.Error("a second stream asked again within the minute")
	}
	if sess.IsStateDue(start.Add(constants.PlayerStateInterval-1)) || !sess.IsStateDue(start.Add(constants.PlayerStateInterval)) {
		t.Error("the second stream is not served after the minute")
	}
	if asked := <-sess.Out; asked.Type != constants.TypeReidentify || len(sess.Out) != 0 {
		t.Errorf("the plugin holds %q and %d further frames", asked.Type, len(sess.Out))
	}
}

func TestAPlayersEventReachesOnlyTheAllowedStream(t *testing.T) {
	subs := NewSubscribers()
	key := rules.PlayerKey("7")
	allowed := state.NewSubscription("a", key, nil, 4)
	allowed.GrantID, allowed.Consumer = "grant-1", "site"
	ended := state.NewSubscription("b", key, nil, 4)
	ended.GrantID, ended.Consumer = "grant-2", "site"
	clan := state.NewSubscription("c", "clan-1", nil, 4)
	clan.Consumer = "site"
	for _, sub := range []*state.Subscription{allowed, ended, clan} {
		subs.Subscribe(sub)
	}

	subs.Forward(types.Tagged{ClanID: key, AccountHash: "7", EventType: "loot", Grants: map[string]bool{"grant-1": true}})
	subs.Forward(types.Tagged{ClanID: key, AccountHash: "7", EventType: "loot"})

	if len(allowed.Out) != 1 || len(ended.Out) != 0 || len(clan.Out) != 0 {
		t.Errorf("the streams hold %d, %d and %d events, want 1, 0 and 0", len(allowed.Out), len(ended.Out), len(clan.Out))
	}
	if census := subs.Census(); census.Streams != 3 || census.Clans != 1 || census.Players != 1 || census.Consumers != 1 {
		t.Errorf("the census reads %+v, want 3 streams, 1 clan, 1 player and 1 consumer", census)
	}
}

func TestAPlayersDataRequestIsAnsweredFromAnyClan(t *testing.T) {
	d := NewDataRequests(1 << 10)
	id, decided, _, ok := d.Open(DataRequestOpening{ClanID: rules.PlayerKey("7"), AccountHash: "7", Switches: []string{"streamBank"}})
	if !ok {
		t.Fatal("the registry refused the first request for the player")
	}
	d.Respond(id, "any clan", "8", constants.ActionConfirm)
	if len(decided) != 0 {
		t.Fatal("another account decided the player's request")
	}
	d.Respond(id, "any clan", "7", constants.ActionConfirm)
	if len(decided) != 1 {
		t.Fatal("the player's own answer was not taken")
	}
	if !d.Collect(id, "", "7", "streamBank", json.RawMessage(`{"type":"bank_open"}`)) {
		t.Fatal("an item the player sent with no clan was refused")
	}
}
