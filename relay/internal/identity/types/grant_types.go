// Package types holds the shapes identity persists.
//
// Everything here is configuration: who exists, what they own, and who may read
// what. No payload shape belongs in this package, and a payload field appearing
// in one of these structs is the signal that the persistence line has moved.
package types

import "time"

// AccountKind separates the two populations. They share an auth surface and
// nothing else: a clan account grants access, a consumer account holds keys.
// Keeping them one table with a kind rather than two tables means one login
// path, and keeping the kind explicit means a consumer can never be mistaken
// for the party that authorizes it.
type AccountKind string

// The two account kinds.
const (
	KindClan     AccountKind = "clan"
	KindConsumer AccountKind = "consumer"
)

// Account is a login. Auth material lives beside it rather than in it, because
// one account carries several credentials — an OAuth binding and any number of
// passkeys.
type Account struct {
	ID        string
	Kind      AccountKind
	Display   string
	CreatedAt time.Time
}

// Clan is a clan as the platform knows it.
//
// Name is what the plugin reports from in game and is how ingest finds this
// row. It is not stable — a clan can rename in game — so nothing else keys on
// it; ID is the anchor everywhere downstream.
//
// There is deliberately no owner field. Authority is live in-game rank, checked
// at the moment of the action against the identity frame, so storing an owner
// would create a second answer that drifts from the game. A clan whose
// leadership changes needs no migration and no recovery path: whoever holds
// Owner or Deputy Owner now is who can act now. See identity/policies.
type Clan struct {
	ID         string
	Name       string
	VerifiedAt time.Time
}

// Verified reports whether a clan has proved it exists under someone's control.
//
// This is the gate's second condition. An unverified clan is one anybody could
// have named by typing it in game, so admitting its telemetry would let a
// stranger inject payloads attributed to someone else's clan.
//
// Verification is a one-time fact — a ranked member consented once — and is
// separate from authority, which is re-checked live on every action.
func (c Clan) Verified() bool {
	return !c.VerifiedAt.IsZero()
}

// GrantState is where a consumer's request has got to.
type GrantState string

// The grant lifecycle. A refused request is kept rather than deleted so a
// consumer cannot clear a refusal by asking again.
const (
	GrantPending GrantState = "pending"
	GrantActive  GrantState = "active"
	GrantRefused GrantState = "refused"
	GrantRevoked GrantState = "revoked"
)

// Grant is one consumer's access to one clan.
//
// Created by a consumer requesting and a ranked in-game member approving. The
// consumer never creates or widens its own grant — that is the whole point of
// the shape, and a code path that lets it is the bug this type exists to
// prevent.
//
// DecidedByRSN records who approved, as observed at the moment of consent. It is
// an audit fact rather than an authority: a later action by that player is
// re-checked against their rank then, not against this row.
//
// Streams empty means every stream. A new grant carries all of them because an
// integration that starts refusing everything until someone visits a settings
// page gets reported as broken rather than configured.
type Grant struct {
	ClanID       string
	ConsumerID   string
	State        GrantState
	Streams      []string
	RequestedAt  time.Time
	DecidedAt    time.Time
	DecidedByRSN string
}

// Allows reports whether this grant permits reading streamType.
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
