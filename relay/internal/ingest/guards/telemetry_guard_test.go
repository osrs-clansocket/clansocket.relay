package guards

import (
	"testing"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

func admitted(observedAgo time.Duration, now time.Time) Session {
	return Session{
		Authenticated: true,
		ClanID:        "clan-1",
		ClanVerified:  true,
		Identity: types.Identity{
			AccountHash: "hash-1",
			LoggedIn:    true,
			ObservedAt:  now.Add(-observedAgo).UnixMilli(),
		},
	}
}

func TestAdmitsFreshSession(t *testing.T) {
	now := time.Now()
	ok, reason := New(time.Minute).Admit(admitted(time.Second, now), now)
	if !ok {
		t.Fatalf("fresh session refused: %s", reason)
	}
}

func TestConditionsRunCheapestFirst(t *testing.T) {
	now := time.Now()
	g := New(time.Minute)

	// Every condition fails at once. The reported reason must be the first,
	// because an unauthenticated flood must not reach clan resolution.
	s := admitted(time.Hour, now)
	s.Authenticated = false
	s.ClanVerified = false
	s.Identity.LoggedIn = false

	ok, reason := g.Admit(s, now)
	if ok {
		t.Fatal("admitted a session failing every condition")
	}
	if reason != ReasonUnauthenticated {
		t.Fatalf("reason = %q, want %q — ordering regressed", reason, ReasonUnauthenticated)
	}
}

func TestRefusals(t *testing.T) {
	now := time.Now()
	g := New(time.Minute)

	cases := []struct {
		name   string
		mutate func(*Session)
		want   Reason
	}{
		{"unauthenticated", func(s *Session) { s.Authenticated = false }, ReasonUnauthenticated},
		{"no clan", func(s *Session) { s.ClanID = "" }, ReasonClanUnverified},
		{"clan unverified", func(s *Session) { s.ClanVerified = false }, ReasonClanUnverified},
		{"logged out", func(s *Session) { s.Identity.LoggedIn = false }, ReasonLoggedOut},
		{"stale identity", func(s *Session) { s.Identity.ObservedAt = now.Add(-time.Hour).UnixMilli() }, ReasonIdentityStale},
		{"absent timestamp", func(s *Session) { s.Identity.ObservedAt = 0 }, ReasonIdentityStale},
		{"future timestamp", func(s *Session) { s.Identity.ObservedAt = now.Add(time.Hour).UnixMilli() }, ReasonIdentityStale},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := admitted(time.Second, now)
			tc.mutate(&s)

			ok, reason := g.Admit(s, now)
			if ok {
				t.Fatal("admitted")
			}
			if reason != tc.want {
				t.Fatalf("reason = %q, want %q", reason, tc.want)
			}
		})
	}
}

// A non-positive freshness would disable condition three silently, admitting
// every stale session. It must fall back rather than trust the caller.
func TestZeroFreshnessDoesNotDisableStalenessCheck(t *testing.T) {
	now := time.Now()
	s := admitted(365*24*time.Hour, now)

	if ok, _ := New(0).Admit(s, now); ok {
		t.Fatal("a year-old identity was admitted under zero freshness")
	}
}
