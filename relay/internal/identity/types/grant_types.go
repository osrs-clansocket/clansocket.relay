package types

import "time"

type AccountKind string

const (
	KindClan     AccountKind = "clan"
	KindConsumer AccountKind = "consumer"
)

type Account struct {
	ID        string
	Kind      AccountKind
	Display   string
	CreatedAt time.Time
}

type Clan struct {
	ID         string
	Name       string
	VerifiedAt time.Time
}

func (c Clan) Verified() bool {
	return !c.VerifiedAt.IsZero()
}

type GrantState string

const (
	GrantPending GrantState = "pending"
	GrantActive  GrantState = "active"
	GrantRefused GrantState = "refused"
	GrantRevoked GrantState = "revoked"
)

type Grant struct {
	ClanID       string
	ConsumerID   string
	State        GrantState
	Streams      []string
	RequestedAt  time.Time
	DecidedAt    time.Time
	DecidedByRSN string
}

func (g Grant) Allows(streamType string) bool {
	if g.State != GrantActive {
		return false
	}
	if len(g.Streams) == 0 {
		return true
	}
	for _, s := range g.Streams {
		if s == streamType {
			return true
		}
	}
	return false
}
