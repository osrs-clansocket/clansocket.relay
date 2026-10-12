package coordinators

import (
	"crypto/ed25519"
	"sync"
	"time"

	"clansocket-go-app/internal/identity/policies"
	"clansocket-go-app/internal/ingest/types"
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
	mu        sync.Mutex
	pending   map[int64]claim
	next      int64
}

func NewNotary(authority *policies.GrantAuthority, grantTTL time.Duration) *Notary {
	return &Notary{authority: authority, ttl: grantTTL, pending: make(map[int64]claim)}
}

func (n *Notary) Open(clanName string, consumerKey ed25519.PublicKey) (int64, <-chan ClaimResult) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.next++
	id := n.next
	result := make(chan ClaimResult, 1)
	n.pending[id] = claim{clanName: clanName, consumerKey: consumerKey, result: result}
	return id, result
}

func (n *Notary) Cancel(id int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.pending, id)
}

func (n *Notary) Complete(id int64, respondingClan string, confirmer types.Confirmer, now time.Time) bool {
	n.mu.Lock()
	c, ok := n.pending[id]
	if ok {
		delete(n.pending, id)
	}
	n.mu.Unlock()

	if !ok || c.clanName != respondingClan || !policies.RankEligible(confirmer.ClanRank) {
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
