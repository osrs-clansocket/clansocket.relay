package coordinators

import (
	"crypto/ed25519"
	"time"

	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/registries"
)

type ClaimResult struct {
	Grant     string
	Confirmer types.Confirmer
}

type claim struct {
	clanName    string
	consumerKey ed25519.PublicKey
	result      chan ClaimResult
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
	result := make(chan ClaimResult, 1)
	id := n.pending.Open(claim{clanName: clanName, consumerKey: consumerKey, result: result})
	return id, result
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

	c.result <- ClaimResult{
		Grant: n.authority.Sign(policies.Grant{
			ClanName:    c.clanName,
			ConsumerKey: c.consumerKey,
			IssuedAt:    now.UnixMilli(),
			ExpiresAt:   now.Add(n.ttl).UnixMilli(),
		}),
		Confirmer: confirmer,
	}
	return true
}
