package counters

import (
	"sync/atomic"

	"relay/core/types"
	"relay/runtime/signals"
)

type Command struct {
	pulse         *signals.Pulse
	requests      *Breakdown
	byType        *Breakdown
	revokes       *Breakdown
	frames        atomic.Uint64
	streamsClosed atomic.Uint64
}

func NewCommand(pulse *signals.Pulse) *Command {
	return &Command{
		pulse:    pulse,
		requests: NewBreakdown(pulse),
		byType:   NewBreakdown(pulse),
		revokes:  NewBreakdown(pulse),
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

func (c *Command) Take(held types.CommandReading) {
	c.requests.Take(held.Requests)
	c.byType.Take(held.ByType)
	c.revokes.Take(held.Revokes)
	c.frames.Add(held.FramesSent)
	c.streamsClosed.Add(held.StreamsRevoked)
}

func (c *Command) Read() types.CommandReading {
	return types.CommandReading{
		Requests:       c.requests.Read(),
		ByType:         c.byType.Read(),
		Revokes:        c.revokes.Read(),
		FramesSent:     c.frames.Load(),
		StreamsRevoked: c.streamsClosed.Load(),
	}
}
