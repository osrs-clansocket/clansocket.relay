package guards

import (
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

type Reason string

const (
	ReasonUnauthenticated Reason = "unauthenticated"
	ReasonClanUnverified  Reason = "clan_unverified"
	ReasonIdentityStale   Reason = "identity_stale"
	ReasonLoggedOut       Reason = "logged_out"
)

type Session struct {
	Authenticated bool
	ClanID        string
	ClanVerified  bool
	Identity      types.Identity
}

type Guard struct {
	freshness time.Duration
}

func New(freshness time.Duration) *Guard {
	if freshness <= 0 {
		freshness = defaultFreshness
	}
	return &Guard{freshness: freshness}
}

const defaultFreshness = 10 * time.Minute

func (g *Guard) Admit(s Session, now time.Time) (bool, Reason) {
	if !s.Authenticated {
		return false, ReasonUnauthenticated
	}
	if s.ClanID == "" || !s.ClanVerified {
		return false, ReasonClanUnverified
	}
	if !g.fresh(s.Identity.ObservedAt, now) {
		return false, ReasonIdentityStale
	}
	if !s.Identity.LoggedIn {
		return false, ReasonLoggedOut
	}
	return true, ""
}

func (g *Guard) fresh(observedAt int64, now time.Time) bool {
	if observedAt <= 0 {
		return false
	}
	age := now.Sub(time.UnixMilli(observedAt))
	if age < 0 {
		return false
	}
	return age <= g.freshness
}
