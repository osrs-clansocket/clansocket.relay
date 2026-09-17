package stores

import (
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/identity/types"
)

type Consent struct {
	mu       sync.Mutex
	byID     map[string]*types.ConsentRequest
	byRSN    map[string][]string
	sweepAt  time.Time
	interval time.Duration
}

func NewConsent(sweepInterval time.Duration, now time.Time) *Consent {
	return &Consent{
		byID:     make(map[string]*types.ConsentRequest),
		byRSN:    make(map[string][]string),
		interval: sweepInterval,
		sweepAt:  now.Add(sweepInterval),
	}
}

func (c *Consent) Open(req *types.ConsentRequest) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.sweep(req.RequestedAt)
	c.byID[req.ID] = req
	key := foldRSN(req.TargetRSN)
	c.byRSN[key] = append(c.byRSN[key], req.ID)
}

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

func (c *Consent) Cancel(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if req, ok := c.byID[id]; ok {
		c.drop(req)
	}
}

func (c *Consent) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.byID)
}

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
