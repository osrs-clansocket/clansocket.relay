package registries

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"relay/core/types"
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
