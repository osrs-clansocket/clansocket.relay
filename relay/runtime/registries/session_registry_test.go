package registries

import (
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
