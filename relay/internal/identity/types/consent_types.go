package types

import "time"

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

func (r ConsentRequest) Expired(now time.Time) bool {
	if r.ExpiresAt.IsZero() {
		return true
	}
	return !now.Before(r.ExpiresAt)
}
