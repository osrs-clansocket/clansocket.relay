package listeners

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/types"
)

const (
	closeAuthTimeout = websocket.StatusCode(4001)
	nonceSize        = 32
)

type Config struct {
	Buffer       int
	ReadLimit    int64
	AuthTimeout  time.Duration
	PingInterval time.Duration
	PongTimeout  time.Duration
}

type StreamCounters interface {
	Opened()
	Authenticated()
	AuthFailed(reason string)
	Closed(cause ingestcounters.Cause, lived time.Duration)
	Received(bytes int, now time.Time)
	Sent(bytes int, now time.Time)
	Delivered(now time.Time)
	Pinged(rtt time.Duration)
}

type Listener struct {
	cfg         Config
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	subscribers *registries.Subscribers
	counters    StreamCounters
}

func New(cfg Config, authority *policies.GrantAuthority, revocations *identitystores.Revocations, subscribers *registries.Subscribers, counters StreamCounters) *Listener {
	return &Listener{cfg: cfg, authority: authority, revocations: revocations, subscribers: subscribers, counters: counters}
}

func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clan := types.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(l.cfg.ReadLimit)
	defer func() { _ = conn.CloseNow() }()

	l.run(r.Context(), conn, clan)
}

type stream struct {
	conn    *websocket.Conn
	closing ingestcounters.Closing
	opened  time.Time
}

func (l *Listener) run(parent context.Context, conn *websocket.Conn, clan string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	s := &stream{conn: conn, opened: time.Now()}
	l.counters.Opened()
	defer func() { l.counters.Closed(s.closing.Or(ingestcounters.CauseConnectionLost), time.Since(s.opened)) }()

	grant, grantID, ok := l.authenticate(ctx, s, clan)
	if !ok {
		return
	}
	l.counters.Authenticated()

	sub := registries.NewSubscription(factories.NewSessionID(time.Now()), clan, nil, l.cfg.Buffer)
	sub.GrantID = grantID
	sub.Consumer = base64.RawURLEncoding.EncodeToString(grant.ConsumerKey)
	l.subscribers.Subscribe(sub)
	defer l.subscribers.Unsubscribe(clan, sub.ID)

	live := newLiveness(s, l.cfg.PongTimeout)
	defer live.stop()

	go l.write(ctx, s, sub.Out, live)
	go closeOnEnd(ctx, s, sub)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			s.closing.Mark(ingestcounters.PeerCause(err))
			return
		}
		now := time.Now()
		l.counters.Received(len(data), now)
		l.control(sub, live, data, now)
	}
}

func (l *Listener) authenticate(ctx context.Context, s *stream, clan string) (policies.Grant, string, bool) {
	timer := time.AfterFunc(l.cfg.AuthTimeout, func() {
		s.closing.Mark(counters.CauseAuthTimeout)
		_ = s.conn.Close(closeAuthTimeout, "auth timeout")
	})
	defer timer.Stop()

	var auth struct {
		Type  string `json:"type"`
		Grant string `json:"grant"`
	}
	if !l.readJSON(ctx, s, &auth) || auth.Type != constants.TypeAuth {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailAuthExpected)
	}

	now := time.Now()
	grantID := policies.GrantID(auth.Grant)
	grant, ok := l.authority.Verify(auth.Grant, now)
	if !ok || grant.ClanName != clan || l.revocations.Revoked(grantID, now) {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailInvalidGrant)
	}

	nonce := newNonce()
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeChallenge, constants.FieldNonce: nonce})

	var proof struct {
		Type      string `json:"type"`
		Signature string `json:"signature"`
	}
	if !l.readJSON(ctx, s, &proof) || proof.Type != constants.TypeProof {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailProofExpected)
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(proof.Signature)
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, []byte(nonce), sig) {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailInvalidProof)
	}

	if !timer.Stop() {
		return policies.Grant{}, "", false
	}
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeAuthOK})
	return grant, grantID, true
}

func (l *Listener) deny(ctx context.Context, s *stream, reason string) bool {
	s.closing.Mark(counters.CauseAuthFailed)
	l.counters.AuthFailed(reason)
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeAuthFail, constants.FieldReason: reason})
	_ = s.conn.Close(websocket.StatusPolicyViolation, "auth failed")
	return false
}

func closeOnEnd(ctx context.Context, s *stream, sub *registries.Subscription) {
	select {
	case <-sub.Ended():
		s.closing.Mark(counters.CauseGrantRevoked)
		_ = s.conn.Close(websocket.StatusPolicyViolation, "grant revoked")
	case <-ctx.Done():
	}
}

func (l *Listener) write(ctx context.Context, s *stream, out chan types.Tagged, live *liveness) {
	var pings <-chan time.Time
	if l.cfg.PingInterval > 0 {
		ticker := time.NewTicker(l.cfg.PingInterval)
		defer ticker.Stop()
		pings = ticker.C
	}

	for {
		select {
		case <-ctx.Done():
			return
		case t := <-out:
			now := time.Now()
			frame := map[string]any{
				constants.FieldType:        constants.TypeEvent,
				constants.FieldEvent:       t.EventType,
				constants.FieldID:          factories.NewSessionID(now),
				constants.FieldAccountHash: t.AccountHash,
				constants.FieldData:        t.Body,
			}
			if err := l.writeFrame(ctx, s, frame); err != nil {
				return
			}
			l.counters.Delivered(now)
		case <-pings:
			now := time.Now()
			live.pinged(now)
			if err := l.writeFrame(ctx, s, map[string]any{constants.FieldType: constants.TypePing, constants.FieldTimestamp: now.UnixMilli()}); err != nil {
				return
			}
		}
	}
}

func (l *Listener) send(ctx context.Context, s *stream, v any) {
	_ = l.writeFrame(ctx, s, v)
}

func (l *Listener) readJSON(ctx context.Context, s *stream, v any) bool {
	_, data, err := s.conn.Read(ctx)
	if err != nil {
		return false
	}
	l.counters.Received(len(data), time.Now())
	return json.Unmarshal(data, v) == nil
}

func (l *Listener) writeFrame(ctx context.Context, s *stream, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	if err := s.conn.Write(ctx, websocket.MessageText, data); err != nil {
		return err
	}
	l.counters.Sent(len(data), time.Now())
	return nil
}

func newNonce() string {
	b := make([]byte, nonceSize)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (l *Listener) control(sub *registries.Subscription, live *liveness, data []byte, now time.Time) {
	var msg struct {
		Type   string   `json:"type"`
		Events []string `json:"events"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	switch msg.Type {
	case constants.TypeSubscribe:
		sub.Subscribe(msg.Events)
	case constants.TypeUnsubscribe:
		sub.Unsubscribe(msg.Events)
	case constants.TypePong:
		if rtt, ok := live.pong(now); ok {
			l.counters.Pinged(rtt)
		}
	}
}

type liveness struct {
	timeout time.Duration
	timer   *time.Timer
	sentAt  atomic.Int64
}

func newLiveness(s *stream, timeout time.Duration) *liveness {
	v := &liveness{timeout: timeout}
	if timeout > 0 {
		v.timer = time.AfterFunc(timeout, func() {
			s.closing.Mark(ingestcounters.CausePongTimeout)
			_ = s.conn.Close(websocket.StatusPolicyViolation, "pong timeout")
		})
	}
	return v
}

func (v *liveness) pinged(now time.Time) {
	v.sentAt.Store(now.UnixNano())
}

func (v *liveness) pong(now time.Time) (time.Duration, bool) {
	if v.timer != nil {
		v.timer.Reset(v.timeout)
	}
	sent := v.sentAt.Swap(0)
	if sent == 0 {
		return 0, false
	}
	return now.Sub(time.Unix(0, sent)), true
}

func (v *liveness) stop() {
	if v.timer != nil {
		v.timer.Stop()
	}
}
