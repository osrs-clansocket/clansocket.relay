package listeners

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/ingest/caches"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/guards"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

const (
	commandBuffer      = 64
	forwardedForHeader = "X-Forwarded-For"
)

type Sink interface {
	Forward(types.Tagged)
}

type Counters interface {
	Accepted(clanID, eventType string)
	Refused(reason guards.Reason)
	Duplicate()
	Throttled()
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
	claims   ClaimSink
	verifies VerifySink
}

func New(cfg Config, sessions *stores.Sessions, sink Sink, counters Counters, claims ClaimSink, verifies VerifySink) *Listener {
	return &Listener{
		cfg:      cfg,
		guard:    guards.New(cfg.Freshness),
		sessions: sessions,
		cap:      throttling.NewAccountCap(cfg.SocketsPerHash),
		sink:     sink,
		counters: counters,
		claims:   claims,
		verifies: verifies,
	}
}

func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l.cfg.UpgradeLimiter != nil && !l.cfg.UpgradeLimiter.Allow(l.clientIP(r), time.Now()) {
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

func (l *Listener) clientIP(r *http.Request) string {
	if l.cfg.TrustForwarded {
		first, _, _ := strings.Cut(r.Header.Get(forwardedForHeader), ",")
		if first = strings.TrimSpace(first); first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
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
	defer l.closeSession(sess)

	if l.cfg.IdentityTimeout > 0 {
		timer := time.AfterFunc(l.cfg.IdentityTimeout, func() {
			if !sess.Authenticated() {
				_ = conn.Close(websocket.StatusPolicyViolation, constants.ReasonIdentityTimeout)
			}
		})
		defer timer.Stop()
	}

	go l.write(ctx, conn, sess)
	go l.heartbeat(ctx, conn)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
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
		}
	}
}

func (l *Listener) heartbeat(ctx context.Context, conn *websocket.Conn) {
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
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				_ = conn.Close(websocket.StatusPolicyViolation, constants.ReasonPongTimeout)
				return
			}
		}
	}
}

func (l *Listener) closeSession(sess *stores.Session) {
	if hash, _ := sess.Account(); hash != "" {
		l.cap.Release(hash)
	}
	l.sessions.Close(sess.ID)
}

func (l *Listener) send(sess *stores.Session, f types.Frame) {
	select {
	case sess.Out <- f:
	default:
	}
}
