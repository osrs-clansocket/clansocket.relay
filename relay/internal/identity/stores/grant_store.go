package stores

import (
	"strings"
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/policies"
	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

// Grants holds which consumers may read which clans.
//
// The asymmetry between granting and revoking is deliberate and is the reason
// these are two methods rather than one setter. Granting requires an in-game
// answer from a ranked member, because the cost of a wrong grant is a data
// leak. Revoking requires far less, because the cost of a wrong revoke is a
// clan re-granting something it wanted. Failing in the safe direction is worth
// the asymmetry.
type Grants struct {
	mu sync.RWMutex
	// keyed clan then consumer, because every read is "may this consumer see
	// this clan" and fan-out does one per connection rather than per payload.
	byClan map[string]map[string]*types.Grant
}

// NewGrants builds an empty table.
func NewGrants() *Grants {
	return &Grants{byClan: make(map[string]map[string]*types.Grant)}
}

// Approve turns a consent request into an active grant.
//
// The authority is checked here rather than trusted from the caller. Rank and
// clan-match are re-read from the live identity frame at the moment of the
// answer, so a player demoted between requesting and answering cannot approve,
// and a ranked member of another clan cannot answer for this one.
//
// A new grant carries every stream. The clan narrows afterwards; an integration
// that starts refusing everything until someone finds a settings page gets
// reported as broken rather than configured.
func (g *Grants) Approve(req *types.ConsentRequest, by policies.Authority, rsn string, now time.Time) (*types.Grant, bool) {
	if !by.MayAuthorize(req.ClanID) {
		return nil, false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	grant := &types.Grant{
		ClanID:       req.ClanID,
		ConsumerID:   req.ConsumerID,
		State:        types.GrantActive,
		RequestedAt:  req.RequestedAt,
		DecidedAt:    now,
		DecidedByRSN: rsn,
	}
	g.put(grant)
	return grant, true
}

// Refuse records a rejected request.
//
// The refusal is kept rather than discarded, so a consumer cannot clear it by
// asking again and hoping a different player answers. Re-requesting is allowed;
// pretending the refusal never happened is not.
func (g *Grants) Refuse(req *types.ConsentRequest, by policies.Authority, rsn string, now time.Time) bool {
	if !by.MayAuthorize(req.ClanID) {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.put(&types.Grant{
		ClanID:       req.ClanID,
		ConsumerID:   req.ConsumerID,
		State:        types.GrantRefused,
		RequestedAt:  req.RequestedAt,
		DecidedAt:    now,
		DecidedByRSN: rsn,
	})
	return true
}

// Revoke withdraws access.
//
// Deliberately unauthorized beyond identifying the pair: a consumer may unhook
// itself from its own surface, and a clan may unhook through any path we offer.
// Revoking is the fail-safe direction and gating it would mean a clan that
// wants out has to wait for someone to log in.
func (g *Grants) Revoke(clanID, consumerID string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	grant, ok := g.byClan[clanID][consumerID]
	if !ok || grant.State != types.GrantActive {
		return false
	}
	grant.State = types.GrantRevoked
	grant.DecidedAt = now
	return true
}

// SetStreams narrows what an active grant carries. An empty list restores every
// stream.
func (g *Grants) SetStreams(clanID, consumerID string, streams []string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	grant, ok := g.byClan[clanID][consumerID]
	if !ok || grant.State != types.GrantActive {
		return false
	}
	grant.Streams = append([]string(nil), streams...)
	return true
}

// Allows reports whether a consumer may read a stream of a clan. This is the
// question fan-out asks, once per connection.
func (g *Grants) Allows(clanID, consumerID, streamType string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	grant, ok := g.byClan[clanID][consumerID]
	return ok && grant.Allows(streamType)
}

// ForClan returns every grant recorded against a clan, including refused and
// revoked ones, so a clan can see who has asked as well as who may read.
func (g *Grants) ForClan(clanID string) []types.Grant {
	g.mu.RLock()
	defer g.mu.RUnlock()

	out := make([]types.Grant, 0, len(g.byClan[clanID]))
	for _, grant := range g.byClan[clanID] {
		out = append(out, *grant)
	}
	return out
}

// put writes a grant into the index. The caller holds the lock.
func (g *Grants) put(grant *types.Grant) {
	if g.byClan[grant.ClanID] == nil {
		g.byClan[grant.ClanID] = make(map[string]*types.Grant)
	}
	g.byClan[grant.ClanID][grant.ConsumerID] = grant
}

// foldRSN normalises an in-game display name for comparison. Names are not
// case-stable across the wire, so an exact match would silently never fire.
func foldRSN(rsn string) string {
	return strings.ToLower(strings.TrimSpace(rsn))
}
