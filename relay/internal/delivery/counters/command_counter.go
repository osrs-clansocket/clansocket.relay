package counters

import (
	"sync/atomic"

	ingestcounters "clansocket-go-app/internal/ingest/counters"
)

type Command struct {
	pulse         *ingestcounters.Pulse
	requests      *ingestcounters.Keyed
	byType        *ingestcounters.Keyed
	revokes       *ingestcounters.Keyed
	frames        atomic.Uint64
	streamsClosed atomic.Uint64
}

func NewCommand(pulse *ingestcounters.Pulse) *Command {
	return &Command{
		pulse:    pulse,
		requests: ingestcounters.NewKeyed(pulse),
		byType:   ingestcounters.NewKeyed(pulse),
		revokes:  ingestcounters.NewKeyed(pulse),
	}
}

func (c *Command) Request(outcome string) {
	c.requests.Add(outcome, 1)
}

func (c *Command) Revoke(outcome string) {
	c.revokes.Add(outcome, 1)
}

func (c *Command) Sent(commandType string, delivered int) {
	c.byType.Add(commandType, 1)
	c.frames.Add(uint64(delivered))
	c.pulse.Mark()
}

func (c *Command) Closed(streams int) {
	c.streamsClosed.Add(uint64(streams))
	c.pulse.Mark()
}

type CommandReading struct {
	Requests       map[string]uint64
	ByType         map[string]uint64
	Revokes        map[string]uint64
	FramesSent     uint64
	StreamsRevoked uint64
}

func (c *Command) Read() CommandReading {
	return CommandReading{
		Requests:       c.requests.Read(),
		ByType:         c.byType.Read(),
		Revokes:        c.revokes.Read(),
		FramesSent:     c.frames.Load(),
		StreamsRevoked: c.streamsClosed.Load(),
	}
}
