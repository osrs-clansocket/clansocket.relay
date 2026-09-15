// Package listeners accepts plugin sockets and drives the read loop.
package listeners

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/caches"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/factories"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/guards"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/stores"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/throttling"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

// Sink receives payloads that passed the gate. Fan-out implements it.
//
// Forward must not block on a consumer. A slow subscriber is fan-out's problem
// and is resolved there by dropping to that subscriber; blocking here would
// make one badly-behaved consumer into ingest latency for every player.
type Sink interface {
	Forward(types.Tagged)
}

// Counters records what happened without recording what it was. Counts and
// shapes are safe to keep; payload content is not.
type Counters interface {
	Accepted(clanID, eventType string)
	Refused(reason guards.Reason)
	Duplicate()
	Throttled()
}

// Config holds the tunables the listener needs.
type Config struct {
	Freshness      time.Duration
	DedupWindow    time.Duration
	BucketSize     float64
	BucketRefill   float64
	SocketsPerHash int
	ReadLimit      int64
}

// Listener accepts plugin sockets.
type Listener struct {
	cfg      Config
	guard    *guards.Guard
	sessions *stores.Sessions
	cap      *throttling.AccountCap
	sink     Sink
	counters Counters
}

// New builds a Listener.
func New(cfg Config, sessions *stores.Sessions, sink Sink, counters Counters) *Listener {
	return &Listener{
		cfg:      cfg,
		guard:    guards.New(cfg.Freshness),
		sessions: sessions,
		cap:      throttling.NewAccountCap(cfg.SocketsPerHash),
		sink:     sink,
		counters: counters,
	}
}

// ServeHTTP upgrades a request and runs the read loop until the socket closes.
func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	// ReadLimit is the backpressure cut. A frame larger than this closes the
	// socket rather than allocating for it, and the plugin reconnects.
	conn.SetReadLimit(l.cfg.ReadLimit)
	// The close error is discarded deliberately: by the time this runs the
	// socket is already going away, and there is no action a failed close
	// leaves open to us.
	defer func() { _ = conn.CloseNow() }()

	l.run(r.Context(), conn)
}

func (l *Listener) run(ctx context.Context, conn *websocket.Conn) {
	now := time.Now()
	sess := &stores.Session{
		ID:       factories.NewSessionID(now),
		Bucket:   throttling.NewBucket(l.cfg.BucketSize, l.cfg.BucketRefill, now),
		Dedup:    caches.NewDedup(l.cfg.DedupWindow, now),
		OpenedAt: now,
	}
	l.sessions.Open(sess)
	defer l.closeSession(sess)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		l.consume(sess, data)
	}
}

// closeSession releases everything the socket held. Releasing the account slot
// only when one was acquired keeps the cap's map balanced.
func (l *Listener) closeSession(sess *stores.Session) {
	if sess.Identity.AccountHash != "" {
		l.cap.Release(sess.Identity.AccountHash)
	}
	l.sessions.Close(sess.ID)
}

// consume decodes one frame and routes it. A frame that does not parse is
// dropped without closing the socket: a malformed frame is a client bug, and
// disconnecting would lose the batches around it too.
func (l *Listener) consume(sess *stores.Session, data []byte) {
	now := time.Now()

	if !sess.Bucket.Allow(now) {
		l.counters.Throttled()
		return
	}

	var env types.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return
	}

	admitted, reason := l.guard.Admit(guards.Session{
		Authenticated: sess.Authenticated,
		ClanID:        sess.ClanID,
		ClanVerified:  sess.ClanVerified,
		Identity:      sess.Identity,
	}, now)
	if !admitted {
		l.counters.Refused(reason)
		return
	}

	for _, ev := range env.Events {
		l.forward(sess, ev, now)
	}
}

func (l *Listener) forward(sess *stores.Session, ev types.Event, now time.Time) {
	if !sess.Dedup.Fresh(ev.DedupHash, now) {
		l.counters.Duplicate()
		return
	}
	l.counters.Accepted(sess.ClanID, ev.Type)
	l.sink.Forward(types.Tagged{
		ClanID:      sess.ClanID,
		AccountHash: sess.Identity.AccountHash,
		EventType:   ev.Type,
		ReceivedAt:  now.UnixMilli(),
		Body:        ev.Fields,
	})
}
