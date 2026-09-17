package stores

import (
	"strings"
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/policies"
	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

type Grants struct {
	mu sync.RWMutex
	byClan map[string]map[string]*types.Grant
}

func NewGrants() *Grants {
	return &Grants{byClan: make(map[string]map[string]*types.Grant)}
}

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

func (g *Grants) Allows(clanID, consumerID, streamType string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	grant, ok := g.byClan[clanID][consumerID]
	return ok && grant.Allows(streamType)
}

func (g *Grants) ForClan(clanID string) []types.Grant {
	g.mu.RLock()
	defer g.mu.RUnlock()

	out := make([]types.Grant, 0, len(g.byClan[clanID]))
	for _, grant := range g.byClan[clanID] {
		out = append(out, *grant)
	}
	return out
}

func (g *Grants) put(grant *types.Grant) {
	if g.byClan[grant.ClanID] == nil {
		g.byClan[grant.ClanID] = make(map[string]*types.Grant)
	}
	g.byClan[grant.ClanID][grant.ConsumerID] = grant
}

func foldRSN(rsn string) string {
	return strings.ToLower(strings.TrimSpace(rsn))
}
