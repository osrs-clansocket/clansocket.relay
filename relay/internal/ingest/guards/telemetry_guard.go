// Package guards decides whether a socket may speak.
//
// It never decides what a member shares. Content-level filtering belongs to the
// consumer, which has the relationship with the surface a member actually uses.
package guards

import (
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

// Reason names why a batch was refused. It is a closed set so the counters that
// track refusals have a fixed cardinality — an unbounded reason string is a
// metrics cardinality bomb.
type Reason string

// The four refusal reasons, in the order the gate evaluates them.
const (
	ReasonUnauthenticated Reason = "unauthenticated"
	ReasonClanUnverified  Reason = "clan_unverified"
	ReasonIdentityStale   Reason = "identity_stale"
	ReasonLoggedOut       Reason = "logged_out"
)

// Session is the gate's view of a connected socket. It is deliberately narrower
// than the full session record: the gate should not be able to reach anything it
// does not need to decide.
type Session struct {
	Authenticated bool
	ClanID        string
	ClanVerified  bool
	Identity      types.Identity
}

// Guard holds the one tunable the gate has.
type Guard struct {
	// freshness bounds how old an identity observation may be. Too long and a
	// logged-out session keeps emitting; too short and a slow frame drops a
	// legitimate batch.
	freshness time.Duration
}

// New builds a Guard. A non-positive freshness is a programming error rather
// than a configuration one — it would disable condition three silently — so it
// falls back to a conservative default instead of trusting the caller.
func New(freshness time.Duration) *Guard {
	if freshness <= 0 {
		freshness = defaultFreshness
	}
	return &Guard{freshness: freshness}
}

const defaultFreshness = 10 * time.Minute

// Admit reports whether a session may emit, and why not when it may not.
//
// Conditions run cheapest-first so an unauthenticated flood costs a boolean
// read rather than a clan resolution. A session failing any condition is
// refused whole; there is no partial admission.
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

// fresh reports whether an observation is recent enough to trust.
//
// A zero timestamp is stale rather than fresh: the plugin always stamps one, so
// its absence means the frame did not come from a path we understand. A
// timestamp in the future is also stale — a client clock ahead of ours would
// otherwise buy itself unbounded freshness.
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
