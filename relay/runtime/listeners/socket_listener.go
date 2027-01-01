package listeners

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/predicates"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/caches"
	"relay/runtime/generators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/schedulers"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

const commandBuffer = 64

type Sink interface {
	Forward(types.Tagged)
}

type Counters interface {
	Accepted(eventType string, now time.Time)
	Refused(reason predicates.Reason)
	Duplicate()
	Throttled()
}

type SocketCounters interface {
	Opened()
	Authenticated()
	Closed(cause constants.Cause, lived time.Duration)
	Received(bytes int, now time.Time)
	Sent(bytes int, now time.Time)
	Pinged(rtt time.Duration, now time.Time)
}

type ClaimSink interface {
	Complete(id int64, respondingClan string, confirmer types.Confirmer, now time.Time) bool
	CompletePlayer(id int64, confirmer types.Confirmer, now time.Time) (types.PlayerGrant, bool)
}

type VerifySink interface {
	Complete(id int64, respondingClan, rsn, accountHash string) bool
}

type SocketConfig struct {
	Freshness       time.Duration
	UnauthedBurst   float64
	UnauthedRefill  float64
	AuthedBurst     float64
	AuthedRefill    float64
	SocketsPerHash  int
	ReadLimit       int64
	IdentityTimeout time.Duration
	PingInterval    time.Duration
	PongTimeout     time.Duration
	UpgradeLimiter  *throttling.AddressLimiter
	TrustForwarded  bool
	Lines           *registries.Connections
}

type SocketListener struct {
	cfg      SocketConfig
	guard    *predicates.Guard
	sessions *registries.Sessions
	cap      *throttling.AccountCap
	sink     Sink
	counters Counters
	sockets  SocketCounters
	claims   ClaimSink
	verifies VerifySink
	data     DataSink
	grants   ApprovalSink
	batches  *state.Batches
}

type ApprovalSink interface {
	EndGrant(key, grantID string) int
}

type Consents struct {
	Claims    ClaimSink
	Verifies  VerifySink
	Data      DataSink
	Approvals ApprovalSink
}

func NewSocketListener(cfg SocketConfig, sessions *registries.Sessions, sink Sink, batches Counters, sockets SocketCounters, consents Consents) *SocketListener {
	return &SocketListener{
		cfg:      cfg,
		guard:    predicates.New(cfg.Freshness),
		sessions: sessions,
		cap:      throttling.NewAccountCap(cfg.SocketsPerHash),
		sink:     sink,
		counters: batches,
		sockets:  sockets,
		claims:   consents.Claims,
		verifies: consents.Verifies,
		data:     consents.Data,
		grants:   consents.Approvals,
		batches:  state.NewBatches(constants.BatchWindow),
	}
}

func (l *SocketListener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l.cfg.UpgradeLimiter != nil && !l.cfg.UpgradeLimiter.Allow(readers.ClientIP(r, l.cfg.TrustForwarded), time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	proved, ok := l.cfg.Lines.Prove()
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer proved()
	conn, wire, err := adapters.Accept(w, r)
	if err != nil {
		return
	}
	now := time.Now()
	run := l.opened(conn, wire, &state.Session{
		ID:        generators.NewID(now),
		Bucket:    throttling.NewBucket(l.cfg.UnauthedBurst, l.cfg.UnauthedRefill, now),
		Snapshots: caches.NewSnapshots(),
		Out:       make(chan types.Frame, commandBuffer),
		OpenedAt:  now,
		End:       func() { _ = conn.CloseNow() },
	})
	l.sockets.Opened()
	proved()
	run(r.Context())
}

func (l *SocketListener) opened(conn *websocket.Conn, wire *adapters.Connection, sess *state.Session) func(context.Context) {
	conn.SetReadLimit(l.cfg.ReadLimit)
	line := registries.NewSessionLine(wire, sess)
	l.sessions.Open(sess)
	l.cfg.Lines.Open(line)
	return func(ctx context.Context) {
		defer func() { _ = conn.CloseNow() }()
		l.run(ctx, conn, line)
	}
}

func (l *SocketListener) Prune(now time.Time) {
	l.batches.Prune(now)
	if l.cfg.UpgradeLimiter != nil {
		l.cfg.UpgradeLimiter.Prune(now)
	}
}

func (l *SocketListener) run(parent context.Context, conn *websocket.Conn, line *registries.Line) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	sess := line.Session
	defer l.closeSession(line)

	if l.cfg.IdentityTimeout > 0 {
		timer := time.AfterFunc(time.Until(sess.OpenedAt.Add(l.cfg.IdentityTimeout)), func() {
			if !sess.Authenticated() {
				sess.Closing.Mark(constants.CauseIdentityTimeout)
				_ = conn.Close(websocket.StatusPolicyViolation, constants.ReasonIdentityTimeout)
			}
		})
		defer timer.Stop()
	}

	go l.write(ctx, conn, line)
	go schedulers.Heartbeat{
		Interval:  l.cfg.PingInterval,
		Timeout:   l.cfg.PongTimeout,
		CloseCode: websocket.StatusPolicyViolation,
		Pinged:    l.sockets.Pinged,
	}.Run(ctx, conn, &sess.Closing)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			sess.Closing.Mark(rules.PeerCause(err))
			return
		}
		l.sockets.Received(len(data), time.Now())
		l.consume(conn, sess, data)
	}
}

func (l *SocketListener) written(ctx context.Context, conn *websocket.Conn, f types.Frame) bool {
	data, err := json.Marshal(f)
	if err != nil {
		return true
	}
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		return false
	}
	l.sockets.Sent(len(data), time.Now())
	return true
}

func (l *SocketListener) closeSession(line *registries.Line) {
	sess := line.Session
	l.cfg.Lines.Close(line)
	if line.Wire.IsGiven() {
		l.sessions.Close(sess.ID)
		return
	}
	hash := sess.Leave()
	if hash != "" {
		l.cap.Release(hash)
	}
	l.sessions.Close(sess.ID)
	l.accountGone(hash)
	l.sockets.Closed(sess.Closing.Or(constants.CauseConnectionLost), time.Since(sess.OpenedAt))
}

func (l *SocketListener) send(sess *state.Session, f types.Frame) bool {
	select {
	case sess.Out <- f:
		return true
	default:
		return false
	}
}
