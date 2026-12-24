package counters

import (
	"time"

	"relay/core/types"
	"relay/runtime/signals"
)

type Subscriber struct {
	*Socket
	authFailures *Breakdown
	delivered    *Meter
}

func NewSubscriber(pulse *signals.Pulse) *Subscriber {
	return &Subscriber{
		Socket:       NewSocket(pulse),
		authFailures: NewBreakdown(pulse),
		delivered:    NewMeter(pulse),
	}
}

func (s *Subscriber) AuthFailed(reason string) {
	s.authFailures.Add(reason, 1)
}

func (s *Subscriber) Delivered(now time.Time) {
	s.delivered.Add(1, now.Unix())
}

func (s *Subscriber) Read(second int64) types.SubscriberReading {
	return types.SubscriberReading{
		SocketReading:   s.Socket.Read(second),
		AuthFailures:    s.authFailures.Read(),
		EventsDelivered: s.delivered.Total(),
		EventsPerSecond: s.delivered.Rate(second),
	}
}
