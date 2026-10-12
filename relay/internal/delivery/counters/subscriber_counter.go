package counters

import (
	"time"

	ingestcounters "clansocket-go-app/internal/ingest/counters"
)

const (
	CauseAuthFailed   ingestcounters.Cause = "auth_failed"
	CauseAuthTimeout  ingestcounters.Cause = "auth_timeout"
	CauseGrantRevoked ingestcounters.Cause = "grant_revoked"
)

type Subscriber struct {
	*ingestcounters.Socket
	authFailures *ingestcounters.Keyed
	delivered    *ingestcounters.Meter
}

func NewSubscriber(pulse *ingestcounters.Pulse) *Subscriber {
	return &Subscriber{
		Socket:       ingestcounters.NewSocket(pulse),
		authFailures: ingestcounters.NewKeyed(pulse),
		delivered:    ingestcounters.NewMeter(pulse),
	}
}

func (s *Subscriber) AuthFailed(reason string) {
	s.authFailures.Add(reason, 1)
}

func (s *Subscriber) Delivered(now time.Time) {
	s.delivered.Add(1, now.Unix())
}

type SubscriberReading struct {
	ingestcounters.SocketReading
	AuthFailures    map[string]uint64
	EventsDelivered uint64
	EventsPerSecond float64
}

func (s *Subscriber) Read(second int64) SubscriberReading {
	return SubscriberReading{
		SocketReading:   s.Socket.Read(second),
		AuthFailures:    s.authFailures.Read(),
		EventsDelivered: s.delivered.Total(),
		EventsPerSecond: s.delivered.Rate(second),
	}
}
