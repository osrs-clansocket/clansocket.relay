package stores

import (
	"testing"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

func pending(id, rsn string, now time.Time) *types.ConsentRequest {
	return &types.ConsentRequest{
		ID:          id,
		ConsumerID:  "osrs-clans",
		ClanID:      "clan-1",
		TargetRSN:   rsn,
		RequestedAt: now,
		ExpiresAt:   now.Add(time.Hour),
	}
}

// The replay property: a request made while nobody is online must still reach
// the player when they next send an identity frame. Without it, onboarding only
// works if a ranked member happens to be logged in at that second.
func TestRequestSurvivesUntilThePlayerReturns(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	later := now.Add(30 * time.Minute)
	got := c.PendingFor("Bane", later)
	if len(got) != 1 {
		t.Fatalf("pending = %d, want 1 — the request did not survive to replay", len(got))
	}
}

// In-game display names are not case-stable on the wire.
func TestRSNMatchIsCaseInsensitive(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	for _, spelling := range []string{"bane", "BANE", " Bane "} {
		if len(c.PendingFor(spelling, now)) != 1 {
			t.Fatalf("spelling %q did not match", spelling)
		}
	}
}

func TestExpiredRequestIsNotReplayed(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	if len(c.PendingFor("Bane", now.Add(2*time.Hour))) != 0 {
		t.Fatal("an expired request was replayed")
	}
}

// A replayed request can reach two clients at once. Taking must be atomic so
// answering on both does not open the grant twice.
func TestTakeIsSingleUse(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	if _, ok := c.Take("req-1", now); !ok {
		t.Fatal("first take failed")
	}
	if _, ok := c.Take("req-1", now); ok {
		t.Fatal("the same request was taken twice")
	}
}

func TestTakeRefusesExpired(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	if _, ok := c.Take("req-1", now.Add(2*time.Hour)); ok {
		t.Fatal("an expired request was answerable")
	}
	if c.Count() != 0 {
		t.Fatal("the expired request was left behind")
	}
}

// An absent expiry fails closed rather than lasting forever.
func TestRequestWithNoExpiryIsDead(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)

	req := pending("req-1", "Bane", now)
	req.ExpiresAt = time.Time{}
	c.Open(req)

	if len(c.PendingFor("Bane", now)) != 0 {
		t.Fatal("a request with no expiry was treated as live")
	}
}

func TestCancelWithdrawsTheRequest(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("req-1", "Bane", now))

	c.Cancel("req-1")
	if c.Count() != 0 {
		t.Fatal("cancel left the request in place")
	}
	if len(c.PendingFor("Bane", now)) != 0 {
		t.Fatal("a cancelled request was replayed")
	}
}

func TestSweepDropsExpiredOnWrite(t *testing.T) {
	now := time.Now()
	c := NewConsent(time.Minute, now)
	c.Open(pending("old", "Bane", now))

	// Past both the request's expiry and the sweep deadline.
	c.Open(pending("new", "Other", now.Add(2*time.Hour)))

	if c.Count() != 1 {
		t.Fatalf("count = %d, want 1 — the expired request was not swept", c.Count())
	}
}
