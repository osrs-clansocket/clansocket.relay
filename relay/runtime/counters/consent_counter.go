package counters

import (
	"relay/core/types"
	"relay/runtime/signals"
)

type Consent struct {
	claims   *Breakdown
	verifies *Breakdown
	data     *Breakdown
}

func NewConsent(pulse *signals.Pulse) *Consent {
	return &Consent{claims: NewBreakdown(pulse), verifies: NewBreakdown(pulse), data: NewBreakdown(pulse)}
}

func (c *Consent) Claim(outcome string) {
	c.claims.Add(outcome, 1)
}

func (c *Consent) Verify(outcome string) {
	c.verifies.Add(outcome, 1)
}

func (c *Consent) DataRequest(outcome string) {
	c.data.Add(outcome, 1)
}

func (c *Consent) Take(held types.ConsentReading) {
	c.claims.Take(held.Claims)
	c.verifies.Take(held.Verifies)
	c.data.Take(held.DataRequests)
}

func (c *Consent) Read() types.ConsentReading {
	return types.ConsentReading{Claims: c.claims.Read(), Verifies: c.verifies.Read(), DataRequests: c.data.Read()}
}
