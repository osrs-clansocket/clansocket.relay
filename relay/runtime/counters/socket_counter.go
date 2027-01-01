package counters

import (
	"sync/atomic"
	"time"

	"relay/core/constants"
	"relay/core/types"
	"relay/runtime/signals"
)

type Socket struct {
	pulse         *signals.Pulse
	connections   atomic.Uint64
	authenticated atomic.Uint64
	disconnects   *Breakdown
	bytesIn       *Meter
	bytesOut      *Meter
	ping          *Recent
	session       *Histogram
}

func NewSocket(pulse *signals.Pulse) *Socket {
	return &Socket{
		pulse:       pulse,
		disconnects: NewBreakdown(pulse),
		bytesIn:     NewMeter(pulse),
		bytesOut:    NewMeter(pulse),
		ping:        NewRecent(pulse, constants.PingBoundsMs...),
		session:     NewHistogram(pulse, constants.SessionBoundsSecond...),
	}
}

func (s *Socket) Opened() {
	s.connections.Add(1)
	s.pulse.Mark()
}

func (s *Socket) Authenticated() {
	s.authenticated.Add(1)
	s.pulse.Mark()
}

func (s *Socket) Closed(cause constants.Cause, lived time.Duration) {
	s.disconnects.Add(string(cause), 1)
	s.session.Observe(lived.Seconds())
}

func (s *Socket) Received(bytes int, now time.Time) {
	s.bytesIn.Add(uint64(bytes), now.Unix())
}

func (s *Socket) Sent(bytes int, now time.Time) {
	s.bytesOut.Add(uint64(bytes), now.Unix())
}

func (s *Socket) Pinged(rtt time.Duration, now time.Time) {
	s.ping.Observe(float64(rtt.Microseconds())/1000, now.Unix())
}

func (s *Socket) Totals() types.SocketTotals {
	return types.SocketTotals{
		Connections: s.connections.Load(), Authenticated: s.authenticated.Load(), Disconnects: s.disconnects.Read(),
		BytesIn: s.bytesIn.Total(), BytesOut: s.bytesOut.Total(), RecentPing: s.ping.Slots(), Session: s.session.Counts(),
	}
}

func (s *Socket) Take(held types.SocketTotals) {
	s.connections.Add(held.Connections)
	s.authenticated.Add(held.Authenticated)
	s.disconnects.Take(held.Disconnects)
	s.bytesIn.Take(held.BytesIn)
	s.bytesOut.Take(held.BytesOut)
	s.ping.Take(held.RecentPing)
	s.session.Take(held.Session)
}

func (s *Socket) Read(second int64) types.SocketReading {
	ping := s.ping.Quantiles(second, 0.50, 0.95, 0.99)
	return types.SocketReading{
		Connections:       s.connections.Load(),
		Authenticated:     s.authenticated.Load(),
		Disconnects:       s.disconnects.Read(),
		BytesIn:           s.bytesIn.Total(),
		BytesOut:          s.bytesOut.Total(),
		BytesInPerSecond:  s.bytesIn.Rate(second),
		BytesOutPerSecond: s.bytesOut.Rate(second),
		PingP50Ms:         ping[0],
		PingP95Ms:         ping[1],
		PingP99Ms:         ping[2],
		SessionP50Second:  s.session.Quantile(0.50),
	}
}
