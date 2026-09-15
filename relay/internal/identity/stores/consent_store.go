// Package stores holds identity's live tables.
package stores

import (
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

// Consent holds requests awaiting a player's answer.
//
// A request is durable against nobody being online. It is pushed to a matching
// live session when one exists, and re-pushed when that player's next identity
// frame arrives. Without the replay a consumer could only onboard a clan whose
// ranked member happened to be logged in at that second, which in practice
// means onboarding fails and nobody knows why.
//
// Requests are keyed by RSN because that is what the identity frame carries and
// therefore what a replay can match on.
type Consent struct {
	mu       sync.Mutex
	byID     map[string]*types.ConsentRequest
	byRSN    map[string][]string
	sweepAt  time.Time
	interval time.Duration
}

// NewConsent builds an empty table. The sweep interval bounds how long an
// expired request lingers in memory, not how long it is valid — validity is per
// request, carried by its own ExpiresAt.
func NewConsent(sweepInterval time.Duration, now time.Time) *Consent {
	return &Consent{
		byID:     make(map[string]*types.ConsentRequest),
		byRSN:    make(map[string][]string),
		interval: sweepInterval,
		sweepAt:  now.Add(sweepInterval),
	}
}

// Open records a pending request.
func (c *Consent) Open(req *types.ConsentRequest) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.sweep(req.RequestedAt)
	c.byID[req.ID] = req
	key := foldRSN(req.TargetRSN)
	c.byRSN[key] = append(c.byRSN[key], req.ID)
}

// PendingFor returns the live requests awaiting this RSN.
//
// Called when an identity frame arrives, which is what makes a request survive
// nobody being online at the moment it was made.
func (c *Consent) PendingFor(rsn string, now time.Time) []*types.ConsentRequest {
	c.mu.Lock()
	defer c.mu.Unlock()

	var out []*types.ConsentRequest
	for _, id := range c.byRSN[foldRSN(rsn)] {
		req, ok := c.byID[id]
		if ok && !req.Expired(now) {
			out = append(out, req)
		}
	}
	return out
}

// Take removes a request and returns it, reporting whether it was still live.
//
// Removal and read are one operation so two responses to the same requestId
// cannot both be honoured. A replayed request that the player answers twice —
// once on each of two clients — would otherwise open a grant twice.
func (c *Consent) Take(id string, now time.Time) (*types.ConsentRequest, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	req, ok := c.byID[id]
	if !ok {
		return nil, false
	}
	c.drop(req)
	if req.Expired(now) {
		return nil, false
	}
	return req, true
}

// Cancel withdraws a pending request. The consumer that opened it may withdraw
// it; nobody else can, and withdrawing is not the same as being refused.
func (c *Consent) Cancel(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if req, ok := c.byID[id]; ok {
		c.drop(req)
	}
}

// Count reports how many requests are held.
func (c *Consent) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.byID)
}

// drop removes a request from both indexes. The caller holds the lock.
func (c *Consent) drop(req *types.ConsentRequest) {
	delete(c.byID, req.ID)

	key := foldRSN(req.TargetRSN)
	ids := c.byRSN[key]
	for i, id := range ids {
		if id == req.ID {
			c.byRSN[key] = append(ids[:i], ids[i+1:]...)
			break
		}
	}
	if len(c.byRSN[key]) == 0 {
		delete(c.byRSN, key)
	}
}

// sweep drops expired requests. It runs on the write path rather than on a
// timer, because a background goroutine would be doing work that only matters
// when requests are being made. The caller holds the lock.
func (c *Consent) sweep(now time.Time) {
	if now.Before(c.sweepAt) {
		return
	}
	c.sweepAt = now.Add(c.interval)
	for _, req := range c.byID {
		if req.Expired(now) {
			c.drop(req)
		}
	}
}
