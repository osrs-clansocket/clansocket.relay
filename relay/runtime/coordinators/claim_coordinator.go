package coordinators

import (
	"crypto/ed25519"
	"time"

	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/registries"
)

type ClaimResult struct {
	Grant     string
	Confirmer types.Confirmer
}

type claim struct {
	clanName       string
	requestedRSN   string
	requestingName string
	consumerKey    ed25519.PublicKey
	result         chan ClaimResult
}

type Notary struct {
	authority *policies.GrantAuthority
	ttl       time.Duration
	pending   *registries.Pending[claim]
}

func NewNotary(authority *policies.GrantAuthority, grantTTL time.Duration) *Notary {
	return &Notary{authority: authority, ttl: grantTTL, pending: registries.NewPending[claim]()}
}

func (n *Notary) Open(clanName string, consumerKey ed25519.PublicKey) (int64, <-chan ClaimResult) {
	return n.open(claim{clanName: clanName, consumerKey: consumerKey})
}

func (n *Notary) OpenPlayer(requestedRSN, requestingName string, consumerKey ed25519.PublicKey) (int64, <-chan ClaimResult) {
	return n.open(claim{requestedRSN: rules.FoldRSN(requestedRSN), requestingName: requestingName, consumerKey: consumerKey})
}

func (n *Notary) open(entry claim) (int64, <-chan ClaimResult) {
	entry.result = make(chan ClaimResult, 1)
	return n.pending.Open(entry), entry.result
}

func (n *Notary) Cancel(id int64) {
	n.pending.Cancel(id)
}

func (n *Notary) Complete(id int64, respondingClan string, confirmer types.Confirmer, now time.Time) bool {
	responder := policies.Authority{SocketClanID: respondingClan, ClanRank: confirmer.ClanRank}
	c, ok := n.pending.Take(id, func(waiting claim) bool { return responder.MayAuthorize(waiting.clanName) })
	if !ok {
		return false
	}
	c.result <- ClaimResult{Grant: n.signed(c.clanName, c.consumerKey, now), Confirmer: confirmer}
	return true
}

func (n *Notary) CompletePlayer(id int64, confirmer types.Confirmer, now time.Time) (types.PlayerGrant, bool) {
	key := rules.PlayerKey(confirmer.AccountHash)
	c, ok := n.pending.Take(id, func(waiting claim) bool {
		return key != "" && waiting.requestedRSN != "" && waiting.requestedRSN == rules.FoldRSN(confirmer.RSN)
	})
	if !ok {
		return types.PlayerGrant{}, false
	}
	token := n.signed(key, c.consumerKey, now)
	c.result <- ClaimResult{Grant: token, Confirmer: confirmer}
	return types.PlayerGrant{ID: policies.GrantID(token), RequestingName: c.requestingName, ExpiresAt: now.Add(n.ttl).UnixMilli()}, true
}

func (n *Notary) signed(key string, consumerKey ed25519.PublicKey, now time.Time) string {
	return n.authority.Sign(policies.Grant{
		ClanName:    key,
		ConsumerKey: consumerKey,
		IssuedAt:    now.UnixMilli(),
		ExpiresAt:   now.Add(n.ttl).UnixMilli(),
	})
}
