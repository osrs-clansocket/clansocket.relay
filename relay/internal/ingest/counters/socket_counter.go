package counters

import (
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

const (
	CauseClientClosed      Cause = "client_closed"
	CauseConnectionLost    Cause = "connection_lost"
	CausePongTimeout       Cause = "pong_timeout"
	CauseIdentityTimeout   Cause = "identity_timeout"
	CauseProtocolMismatch  Cause = "protocol_mismatch"
	CauseAccountChanged    Cause = "account_changed"
	CauseUnauthedFlood     Cause = "unauthed_flood"
	CauseReidentifyIgnored Cause = "reidentify_ignored"
	CauseLoggedOutFlood    Cause = "logged_out_flood"
)

var (
	PingBoundsMs        = []float64{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000}
	SessionBoundsSecond = []float64{1, 10, 60, 300, 900, 1800, 3600, 7200, 14400, 28800, 86400}
)

func PeerCause(err error) Cause {
	if websocket.CloseStatus(err) != -1 || errors.Is(err, net.ErrClosed) {
		return CauseClientClosed
	}
	return CauseConnectionLost
}

type Socket struct {
	pulse         *Pulse
	connections   atomic.Uint64
	authenticated atomic.Uint64
	disconnects   *Keyed
	bytesIn       *Meter
	bytesOut      *Meter
	ping          *Histogram
	session       *Histogram
}

func NewSocket(pulse *Pulse) *Socket {
	return &Socket{
		pulse:       pulse,
		disconnects: NewKeyed(pulse),
		bytesIn:     NewMeter(pulse),
		bytesOut:    NewMeter(pulse),
		ping:        NewHistogram(pulse, PingBoundsMs...),
		session:     NewHistogram(pulse, SessionBoundsSecond...),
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

func (s *Socket) Closed(cause Cause, lived time.Duration) {
	s.disconnects.Add(string(cause), 1)
	s.session.Observe(lived.Seconds())
}

func (s *Socket) Received(bytes int, now time.Time) {
	s.bytesIn.Add(uint64(bytes), now.Unix())
}

func (s *Socket) Sent(bytes int, now time.Time) {
	s.bytesOut.Add(uint64(bytes), now.Unix())
}

func (s *Socket) Pinged(rtt time.Duration) {
	s.ping.Observe(float64(rtt.Microseconds()) / 1000)
}

type SocketReading struct {
	Connections       uint64
	Authenticated     uint64
	Disconnects       map[string]uint64
	BytesIn           uint64
	BytesOut          uint64
	BytesInPerSecond  float64
	BytesOutPerSecond float64
	PingP50Ms         *float64
	PingP95Ms         *float64
	PingP99Ms         *float64
	SessionP50Second  *float64
}

func (s *Socket) Read(second int64) SocketReading {
	return SocketReading{
		Connections:       s.connections.Load(),
		Authenticated:     s.authenticated.Load(),
		Disconnects:       s.disconnects.Read(),
		BytesIn:           s.bytesIn.Total(),
		BytesOut:          s.bytesOut.Total(),
		BytesInPerSecond:  s.bytesIn.Rate(second),
		BytesOutPerSecond: s.bytesOut.Rate(second),
		PingP50Ms:         s.ping.Quantile(0.50),
		PingP95Ms:         s.ping.Quantile(0.95),
		PingP99Ms:         s.ping.Quantile(0.99),
		SessionP50Second:  s.session.Quantile(0.50),
	}
}
