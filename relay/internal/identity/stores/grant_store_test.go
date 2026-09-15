package stores

import (
	"testing"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/policies"
	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

func request(now time.Time) *types.ConsentRequest {
	return &types.ConsentRequest{
		ID:           "req-1",
		ConsumerID:   "osrs-clans",
		ConsumerName: "OSRS Clans",
		ClanID:       "clan-1",
		ClanName:     "Varietyz",
		TargetRSN:    "Bane",
		RequestedAt:  now,
		ExpiresAt:    now.Add(time.Hour),
	}
}

func owner() policies.Authority {
	return policies.Authority{SocketClanID: "clan-1", ClanRank: "Owner"}
}

func TestApproveOpensAccess(t *testing.T) {
	now := time.Now()
	g := NewGrants()

	if _, ok := g.Approve(request(now), owner(), "Bane", now); !ok {
		t.Fatal("an Owner of the clan could not approve")
	}
	if !g.Allows("clan-1", "osrs-clans", "loot") {
		t.Fatal("an approved grant does not allow reading")
	}
}

// The whole security property: a consumer opens a request and cannot answer it.
// Approval requires an authority the consumer does not hold, so controlling
// their own site buys them nothing.
func TestConsumerCannotSelfApprove(t *testing.T) {
	now := time.Now()
	g := NewGrants()

	notRanked := []policies.Authority{
		{SocketClanID: "clan-1", ClanRank: "Member"},
		{SocketClanID: "clan-1", ClanRank: ""},
		{SocketClanID: "clan-2", ClanRank: "Owner"},
		{},
	}
	for _, a := range notRanked {
		if _, ok := g.Approve(request(now), a, "Someone", now); ok {
			t.Fatalf("authority %+v approved a grant", a)
		}
		if g.Allows("clan-1", "osrs-clans", "loot") {
			t.Fatalf("authority %+v opened access", a)
		}
	}
}

func TestNewGrantCarriesEveryStream(t *testing.T) {
	now := time.Now()
	g := NewGrants()
	g.Approve(request(now), owner(), "Bane", now)

	for _, s := range []string{"loot", "xp", "clan_chat", "anything"} {
		if !g.Allows("clan-1", "osrs-clans", s) {
			t.Fatalf("a new grant refused stream %q", s)
		}
	}
}

func TestNarrowingStreams(t *testing.T) {
	now := time.Now()
	g := NewGrants()
	g.Approve(request(now), owner(), "Bane", now)

	g.SetStreams("clan-1", "osrs-clans", []string{"loot"})
	if !g.Allows("clan-1", "osrs-clans", "loot") {
		t.Fatal("a named stream was refused")
	}
	if g.Allows("clan-1", "osrs-clans", "xp") {
		t.Fatal("an unnamed stream was allowed after narrowing")
	}

	g.SetStreams("clan-1", "osrs-clans", nil)
	if !g.Allows("clan-1", "osrs-clans", "xp") {
		t.Fatal("clearing the list did not restore every stream")
	}
}

// Revoking is the fail-safe direction and is deliberately not gated on rank.
func TestRevokeNeedsNoRank(t *testing.T) {
	now := time.Now()
	g := NewGrants()
	g.Approve(request(now), owner(), "Bane", now)

	if !g.Revoke("clan-1", "osrs-clans", now) {
		t.Fatal("revoke refused")
	}
	if g.Allows("clan-1", "osrs-clans", "loot") {
		t.Fatal("a revoked grant still allows reading")
	}
	if g.Revoke("clan-1", "osrs-clans", now) {
		t.Fatal("revoking twice reported success")
	}
}

// A refusal is kept so a consumer cannot clear it by asking again and hoping a
// different player answers.
func TestRefusalIsRecorded(t *testing.T) {
	now := time.Now()
	g := NewGrants()

	if !g.Refuse(request(now), owner(), "Bane", now) {
		t.Fatal("refuse rejected a valid authority")
	}
	if g.Allows("clan-1", "osrs-clans", "loot") {
		t.Fatal("a refused request allows reading")
	}

	found := g.ForClan("clan-1")
	if len(found) != 1 || found[0].State != types.GrantRefused {
		t.Fatalf("refusal not recorded: %+v", found)
	}
}

func TestGrantsAreScopedToTheirClan(t *testing.T) {
	now := time.Now()
	g := NewGrants()
	g.Approve(request(now), owner(), "Bane", now)

	if g.Allows("clan-2", "osrs-clans", "loot") {
		t.Fatal("a grant on one clan allowed reading another")
	}
	if g.Allows("clan-1", "someone-else", "loot") {
		t.Fatal("one consumer's grant allowed another consumer")
	}
}
