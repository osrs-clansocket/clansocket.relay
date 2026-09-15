package types

import "time"

// ConsentRequest is a consumer asking a clan for access, awaiting an in-game
// answer.
//
// The consumer opens it and can withdraw it. The consumer cannot answer it —
// that separation is the whole security property. A request travels to the
// player through our channel and the answer returns through our channel, so a
// consumer that controls its own site still cannot manufacture an approval.
//
// TargetRSN is who must answer. It is matched case-insensitively against the
// identity frame, because in-game display names are not case-stable and an
// exact match would silently never fire.
type ConsentRequest struct {
	ID           string
	ConsumerID   string
	ConsumerName string
	ClanID       string
	ClanName     string
	TargetRSN    string
	RequestedAt  time.Time
	ExpiresAt    time.Time
}

// Expired reports whether the window to answer has closed.
//
// A request without an expiry is treated as expired rather than eternal. An
// unbounded prompt would sit in a player's panel forever and would keep a
// consumer's pending access alive indefinitely, so the absent case fails
// closed.
func (r ConsentRequest) Expired(now time.Time) bool {
	if r.ExpiresAt.IsZero() {
		return true
	}
	return !now.Before(r.ExpiresAt)
}
