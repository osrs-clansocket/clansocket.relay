package registries

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/state"
)

func openWithOut(s *Sessions, id, clanID string, buffer int) *state.Session {
	sess := &state.Session{ID: id, Out: make(chan types.Frame, buffer)}
	sess.SetClan(clanID, false)
	s.Open(sess)
	return sess
}

func TestDeliverReachesEverySessionOfTheClan(t *testing.T) {
	s := NewSessions()
	a := openWithOut(s, "a", "clan-1", 1)
	b := openWithOut(s, "b", "clan-1", 1)
	other := openWithOut(s, "c", "clan-2", 1)

	sent := s.Deliver("clan-1", types.Frame{Type: "broadcast"})

	if sent != 2 {
		t.Fatalf("delivered to %d sessions, want 2", sent)
	}
	if len(a.Out) != 1 || len(b.Out) != 1 {
		t.Fatalf("a clan session did not receive the command")
	}
	if len(other.Out) != 0 {
		t.Fatalf("a session on another clan received the command")
	}
}

func sideBySide(workers int, work func(worker int)) {
	start := make(chan struct{})
	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			<-start
			work(worker)
		})
	}
	close(start)
	group.Wait()
}

func TestDeliverLosesNothingWhileSessionsComeAndGo(t *testing.T) {
	const workers, rounds = 8, 50
	s := NewSessions()
	stays := openWithOut(s, "stays", "clan-1", workers*rounds)

	sideBySide(workers, func(worker int) {
		for round := range rounds {
			passing := openWithOut(s, fmt.Sprintf("%d-%d", worker, round), "clan-1", 1)
			passing.SetAccount(passing.ID, passing.ID)
			passing.MarkAuthenticated()
			s.Deliver("clan-1", types.Frame{Type: "broadcast"})
			s.Census()
			s.VersionsAt(Address{Key: "clan-1", AccountHash: passing.ID})
			passing.Leave()
			s.Close(passing.ID)
		}
	})

	if len(stays.Out) != workers*rounds {
		t.Fatalf("the session that stayed received %d of %d commands", len(stays.Out), workers*rounds)
	}
	if s.Count() != 1 {
		t.Fatalf("%d sessions stand after each passing one closed, want 1", s.Count())
	}
}

func TestASessionYieldsItsPlaceToOneOfManyCallers(t *testing.T) {
	const workers = 16
	s := NewSessions()
	held := openWithOut(s, "held", "clan-1", 1)
	held.SetAccount("account", "name")
	held.SetRun("run")

	var taken atomic.Int64
	sideBySide(workers, func(int) {
		if _, ok := s.Yielded("account", "run"); ok {
			taken.Add(1)
		}
	})

	if taken.Load() != 1 {
		t.Fatalf("%d callers took the place of one session, want 1", taken.Load())
	}
}

func TestDeliverSkipsASessionWithNoOutbound(t *testing.T) {
	s := NewSessions()
	openWithOut(s, "a", "clan-1", 1)
	noOut := &state.Session{ID: "b"}
	noOut.SetClan("clan-1", false)
	s.Open(noOut)

	sent := s.Deliver("clan-1", types.Frame{Type: "broadcast"})

	if sent != 1 {
		t.Fatalf("delivered to %d, want 1 — a session with no outbound channel was counted", sent)
	}
}

func TestDeliverDropsOnAFullOutbound(t *testing.T) {
	s := NewSessions()
	full := openWithOut(s, "a", "clan-1", 1)
	full.Out <- types.Frame{Type: "clan_reminder"}

	sent := s.Deliver("clan-1", types.Frame{Type: "broadcast"})

	if sent != 0 {
		t.Fatalf("a full outbound channel accepted a command: sent %d", sent)
	}
	if len(full.Out) != 1 {
		t.Fatalf("the buffered frame was overwritten")
	}
}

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
