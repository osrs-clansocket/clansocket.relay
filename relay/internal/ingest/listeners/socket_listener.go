package listeners

import (
	"context"
	"encoding/json"
	"net/http"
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

const commandBuffer = 64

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
	Complete(id int64, respondingClan, rank string, now time.Time) bool
}

type VerifySink interface {
	Complete(id int64, respondingClan, rsn, accountHash string) bool
}

type Config struct {
	Freshness      time.Duration
	DedupWindow    time.Duration
	BucketSize     float64
	BucketRefill   float64
	SocketsPerHash int
	ReadLimit      int64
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
		ID:       factories.NewSessionID(now),
		Bucket:   throttling.NewBucket(l.cfg.BucketSize, l.cfg.BucketRefill, now),
		Dedup:    caches.NewDedup(l.cfg.DedupWindow, now),
		Out:      make(chan types.Frame, commandBuffer),
		OpenedAt: now,
	}
	l.sessions.Open(sess)
	defer l.closeSession(sess)

	go l.write(ctx, conn, sess)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		l.consume(sess, data)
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

func (l *Listener) closeSession(sess *stores.Session) {
	if sess.Identity.AccountHash != "" {
		l.cap.Release(sess.Identity.AccountHash)
	}
	l.sessions.Close(sess.ID)
}

func (l *Listener) consume(sess *stores.Session, data []byte) {
	now := time.Now()

	if !sess.Bucket.Allow(now) {
		l.counters.Throttled()
		return
	}

	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &head) == nil && head.Type != "" {
		l.handleResponse(sess, head.Type, data, now)
		return
	}

	var env types.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return
	}

	telemetry := make([]types.Event, 0, len(env.Events))
	for _, ev := range env.Events {
		switch ev.Type {
		case constants.TypeIdentity:
			l.handleIdentity(sess, ev, now)
		case constants.TypeLoginState:
			l.handleLoginState(sess, ev)
		default:
			telemetry = append(telemetry, ev)
		}
	}

	if len(telemetry) == 0 {
		return
	}

	clanID, clanVerified := sess.Clan()
	admitted, reason := l.guard.Admit(guards.Session{
		Authenticated: sess.Authenticated,
		ClanID:        clanID,
		ClanVerified:  clanVerified,
		Identity:      sess.Identity,
	}, now)
	if !admitted {
		l.counters.Refused(reason)
		return
	}

	for _, ev := range telemetry {
		l.forward(sess, clanID, ev, now)
	}
}

func (l *Listener) handleIdentity(sess *stores.Session, ev types.Event, now time.Time) {
	var in struct {
		RSN         string `json:"rsn"`
		AccountHash string `json:"accountHash"`
		ClanName    string `json:"clanName"`
		ClanRank    string `json:"clanRank"`
	}
	if err := json.Unmarshal(ev.Fields, &in); err != nil || in.AccountHash == "" {
		return
	}

	if sess.Identity.AccountHash == "" && !l.cap.Acquire(in.AccountHash) {
		l.counters.Refused(guards.ReasonUnauthenticated)
		return
	}

	sess.Authenticated = true
	sess.Identity.AccountHash = in.AccountHash
	sess.Identity.RSN = in.RSN
	sess.Identity.ClanName = in.ClanName
	sess.Identity.ClanRank = in.ClanRank
	sess.Identity.LoggedIn = true
	sess.Identity.ObservedAt = now.UnixMilli()

	clan := types.FoldClan(in.ClanName)
	sess.SetClan(clan, clan != "")

	if !sess.Welcomed {
		l.send(sess, factories.Welcome(sess.ID))
		sess.Welcomed = true
	}
	if clan != "" {
		l.send(sess, factories.IdentityOK())
	}
}

func (l *Listener) handleLoginState(sess *stores.Session, ev types.Event) {
	var in struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(ev.Fields, &in); err != nil {
		return
	}
	switch in.State {
	case constants.StateLoggedIn:
		sess.Identity.LoggedIn = true
	case constants.StateLoginScreen:
		sess.Identity.LoggedIn = false
	}
}

func (l *Listener) handleResponse(sess *stores.Session, frameType string, data []byte, now time.Time) {
	switch frameType {
	case constants.TypeClaimResponse:
		l.handleClaimResponse(sess, data, now)
	case constants.TypeRSNVerifyResponse:
		l.handleVerifyResponse(sess, data)
	}
}

func (l *Listener) handleClaimResponse(sess *stores.Session, data []byte, now time.Time) {
	if l.claims == nil {
		return
	}
	var in struct {
		RequestID int64  `json:"requestId"`
		Action    string `json:"action"`
	}
	if json.Unmarshal(data, &in) != nil || in.Action != constants.ActionConfirm {
		return
	}
	clanID, _ := sess.Clan()
	l.claims.Complete(in.RequestID, clanID, sess.Identity.ClanRank, now)
}

func (l *Listener) handleVerifyResponse(sess *stores.Session, data []byte) {
	if l.verifies == nil {
		return
	}
	var in struct {
		RequestID int64  `json:"requestId"`
		Action    string `json:"action"`
	}
	if json.Unmarshal(data, &in) != nil || in.Action != constants.ActionConfirm {
		return
	}
	clanID, _ := sess.Clan()
	l.verifies.Complete(in.RequestID, clanID, sess.Identity.RSN, sess.Identity.AccountHash)
}

func (l *Listener) send(sess *stores.Session, f types.Frame) {
	select {
	case sess.Out <- f:
	default:
	}
}

func (l *Listener) forward(sess *stores.Session, clanID string, ev types.Event, now time.Time) {
	if !sess.Dedup.Fresh(ev.DedupHash, now) {
		l.counters.Duplicate()
		return
	}
	l.counters.Accepted(clanID, ev.Type)
	l.sink.Forward(types.Tagged{
		ClanID:      clanID,
		AccountHash: sess.Identity.AccountHash,
		EventType:   ev.Type,
		ReceivedAt:  now.UnixMilli(),
		Body:        ev.Fields,
	})
}
