package counters

import (
	ingestcounters "clansocket-go-app/internal/ingest/counters"
)

type Consent struct {
	claims   *ingestcounters.Keyed
	verifies *ingestcounters.Keyed
	data     *ingestcounters.Keyed
}

func NewConsent(pulse *ingestcounters.Pulse) *Consent {
	return &Consent{claims: ingestcounters.NewKeyed(pulse), verifies: ingestcounters.NewKeyed(pulse), data: ingestcounters.NewKeyed(pulse)}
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

type ConsentReading struct {
	Claims       map[string]uint64
	Verifies     map[string]uint64
	DataRequests map[string]uint64
}

func (c *Consent) Read() ConsentReading {
	return ConsentReading{Claims: c.claims.Read(), Verifies: c.verifies.Read(), DataRequests: c.data.Read()}
}
