package listeners

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/ingest/caches"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/guards"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

const commandBuffer = 64

type Sink interface {
	Forward(types.Tagged)
}

type Counters interface {
	Accepted(eventType string, now time.Time)
	Refused(reason guards.Reason)
	Duplicate()
	Throttled()
}

type SocketCounters interface {
	Opened()
	Authenticated()
	Closed(cause counters.Cause, lived time.Duration)
	Received(bytes int, now time.Time)
	Sent(bytes int, now time.Time)
	Pinged(rtt time.Duration)
}

type ClaimSink interface {
	Complete(id int64, respondingClan string, confirmer types.Confirmer, now time.Time) bool
}

type VerifySink interface {
	Complete(id int64, respondingClan, rsn, accountHash string) bool
}

type Config struct {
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
	UpgradeLimiter  *throttling.KeyedLimiter
	TrustForwarded  bool
}

type Listener struct {
	cfg      Config
	guard    *guards.Guard
	sessions *stores.Sessions
	cap      *throttling.AccountCap
	sink     Sink
	counters Counters
	sockets  SocketCounters
	claims   ClaimSink
	verifies VerifySink
	data     DataSink
}

type Consents struct {
	Claims   ClaimSink
	Verifies VerifySink
	Data     DataSink
}

func New(cfg Config, sessions *stores.Sessions, sink Sink, batches Counters, sockets SocketCounters, consents Consents) *Listener {
	return &Listener{
		cfg:      cfg,
		guard:    guards.New(cfg.Freshness),
		sessions: sessions,
		cap:      throttling.NewAccountCap(cfg.SocketsPerHash),
		sink:     sink,
		counters: batches,
		sockets:  sockets,
		claims:   consents.Claims,
		verifies: consents.Verifies,
		data:     consents.Data,
	}
}

func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l.cfg.UpgradeLimiter != nil && !l.cfg.UpgradeLimiter.Allow(throttling.ClientIP(r, l.cfg.TrustForwarded), time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(l.cfg.ReadLimit)
	defer func() { _ = conn.CloseNow() }()

	l.run(r.Context(), conn)
}

func (l *Listener) run(parent context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	now := time.Now()
	sess := &stores.Session{
		ID:        factories.NewSessionID(now),
		Bucket:    throttling.NewBucket(l.cfg.UnauthedBurst, l.cfg.UnauthedRefill, now),
		Snapshots: caches.NewSnapshots(),
		Out:       make(chan types.Frame, commandBuffer),
		OpenedAt:  now,
	}
	l.sessions.Open(sess)
	l.sockets.Opened()
	defer l.closeSession(sess)

	if l.cfg.IdentityTimeout > 0 {
		timer := time.AfterFunc(l.cfg.IdentityTimeout, func() {
			if !sess.Authenticated() {
				sess.Closing.Mark(counters.CauseIdentityTimeout)
				_ = conn.Close(websocket.StatusPolicyViolation, constants.ReasonIdentityTimeout)
			}
		})
		defer timer.Stop()
	}

	go l.write(ctx, conn, sess)
	go l.heartbeat(ctx, conn, sess)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			sess.Closing.Mark(counters.PeerCause(err))
			return
		}
		l.sockets.Received(len(data), time.Now())
		l.consume(conn, sess, data)
	}
}

func (l *Listener) write(ctx context.Context, conn *websocket.Conn, sess *stores.Session) {
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-sess.Out:
			data, err := json.Marshal(f)
			if err != nil {
				continue
			}
			if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
				return
			}
			l.sockets.Sent(len(data), time.Now())
		}
	}
}

func (l *Listener) heartbeat(ctx context.Context, conn *websocket.Conn, sess *stores.Session) {
	if l.cfg.PingInterval <= 0 {
		return
	}
	ticker := time.NewTicker(l.cfg.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, l.cfg.PongTimeout)
			sent := time.Now()
			err := conn.Ping(pingCtx)
			cancel()
			if err == nil {
				l.sockets.Pinged(time.Since(sent))
				continue
			}
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				sess.Closing.Mark(counters.CausePongTimeout)
				_ = conn.Close(websocket.StatusPolicyViolation, constants.ReasonPongTimeout)
			}
			return
		}
	}
}

func (l *Listener) closeSession(sess *stores.Session) {
	hash, _ := sess.Account()
	if hash != "" {
		l.cap.Release(hash)
	}
	l.sessions.Close(sess.ID)
	l.accountGone(hash)
	l.sockets.Closed(sess.Closing.Or(counters.CauseConnectionLost), time.Since(sess.OpenedAt))
}

func (l *Listener) send(sess *stores.Session, f types.Frame) {
	select {
	case sess.Out <- f:
	default:
	}
}
