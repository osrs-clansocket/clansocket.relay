// Package policies holds the rules that decide who may act.
package policies

import "strings"

// eligibleRanks is the closed set of in-game clan ranks that may authorize on a
// clan's behalf. Deputy Owner is included because a clan whose Owner has gone
// inactive still needs someone able to act, which is common enough that
// excluding it would make the platform unusable for those clans.
var eligibleRanks = map[string]bool{
	"owner":        true,
	"deputy owner": true,
}

// Authority is the live claim a socket makes about who is behind it.
//
// Every field is read from the most recent identity frame rather than from
// anything stored. That is the whole design: rank is checked at the moment of
// the action, so authority follows in-game rank automatically. A clan whose
// leadership changes needs no migration, no re-binding and no support path —
// whoever holds the rank now is who can act now.
type Authority struct {
	SocketClanID string
	ClanRank     string
}

// MayAuthorize reports whether this socket may act for clanID.
//
// Both conditions are load-bearing. The clan match stops a ranked member of one
// clan authorizing against another; the rank check stops an ordinary member
// authorizing at all. Either alone is a hole.
func (a Authority) MayAuthorize(clanID string) bool {
	if clanID == "" || a.SocketClanID != clanID {
		return false
	}
	return RankEligible(a.ClanRank)
}

// RankEligible reports whether an in-game clan rank may authorize.
//
// Comparison folds case because the rank arrives as display text from the game
// client, and matching it exactly would make authorization depend on how a
// string happened to be capitalised upstream. An empty rank is never eligible:
// the identity frame carries the rank optionally, and treating absent as
// permitted would admit every socket that simply omitted it.
func RankEligible(rank string) bool {
	return eligibleRanks[strings.ToLower(strings.TrimSpace(rank))]
}
