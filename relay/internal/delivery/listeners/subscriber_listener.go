package listeners

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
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

type Listener struct {
	cfg         Config
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	subscribers *registries.Subscribers
}

func New(cfg Config, authority *policies.GrantAuthority, revocations *identitystores.Revocations, subscribers *registries.Subscribers) *Listener {
	return &Listener{cfg: cfg, authority: authority, revocations: revocations, subscribers: subscribers}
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

func (l *Listener) run(parent context.Context, conn *websocket.Conn, clan string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	grantID, ok := l.authenticate(ctx, conn, clan)
	if !ok {
		return
	}

	sub := registries.NewSubscription(factories.NewSessionID(time.Now()), clan, nil, l.cfg.Buffer)
	sub.GrantID = grantID
	l.subscribers.Subscribe(sub)
	defer l.subscribers.Unsubscribe(clan, sub.ID)

	live := newLiveness(conn, l.cfg.PongTimeout)
	defer live.stop()

	go l.write(ctx, conn, sub.Out)
	go closeOnEnd(ctx, conn, sub)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		control(sub, live, data)
	}
}

func (l *Listener) authenticate(ctx context.Context, conn *websocket.Conn, clan string) (string, bool) {
	timer := time.AfterFunc(l.cfg.AuthTimeout, func() {
		_ = conn.Close(closeAuthTimeout, "auth timeout")
	})
	defer timer.Stop()

	var auth struct {
		Type  string `json:"type"`
		Grant string `json:"grant"`
	}
	if !readJSON(ctx, conn, &auth) || auth.Type != constants.TypeAuth {
		return "", l.deny(ctx, conn, "auth expected")
	}

	now := time.Now()
	grantID := policies.GrantID(auth.Grant)
	grant, ok := l.authority.Verify(auth.Grant, now)
	if !ok || grant.ClanName != clan || l.revocations.Revoked(grantID, now) {
		return "", l.deny(ctx, conn, "invalid-grant")
	}

	nonce := newNonce()
	l.send(ctx, conn, map[string]any{constants.FieldType: constants.TypeChallenge, constants.FieldNonce: nonce})

	var proof struct {
		Type      string `json:"type"`
		Signature string `json:"signature"`
	}
	if !readJSON(ctx, conn, &proof) || proof.Type != constants.TypeProof {
		return "", l.deny(ctx, conn, "proof expected")
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(proof.Signature)
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, []byte(nonce), sig) {
		return "", l.deny(ctx, conn, "invalid-proof")
	}

	if !timer.Stop() {
		return "", false
	}
	l.send(ctx, conn, map[string]any{constants.FieldType: constants.TypeAuthOK})
	return grantID, true
}

func (l *Listener) deny(ctx context.Context, conn *websocket.Conn, reason string) bool {
	l.send(ctx, conn, map[string]any{constants.FieldType: constants.TypeAuthFail, constants.FieldReason: reason})
	_ = conn.Close(websocket.StatusPolicyViolation, "auth failed")
	return false
}

func closeOnEnd(ctx context.Context, conn *websocket.Conn, sub *registries.Subscription) {
	select {
	case <-sub.Ended():
		_ = conn.Close(websocket.StatusPolicyViolation, "grant revoked")
	case <-ctx.Done():
	}
}

func (l *Listener) write(ctx context.Context, conn *websocket.Conn, out chan types.Tagged) {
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
			frame := map[string]any{
				constants.FieldType:        constants.TypeEvent,
				constants.FieldEvent:       t.EventType,
				constants.FieldID:          factories.NewSessionID(time.Now()),
				constants.FieldAccountHash: t.AccountHash,
				constants.FieldData:        t.Body,
			}
			if err := writeFrame(ctx, conn, frame); err != nil {
				return
			}
		case <-pings:
			if err := writeFrame(ctx, conn, map[string]any{constants.FieldType: constants.TypePing, constants.FieldTimestamp: time.Now().UnixMilli()}); err != nil {
				return
			}
		}
	}
}

func (l *Listener) send(ctx context.Context, conn *websocket.Conn, v any) {
	_ = writeFrame(ctx, conn, v)
}

func readJSON(ctx context.Context, conn *websocket.Conn, v any) bool {
	_, data, err := conn.Read(ctx)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

func writeFrame(ctx context.Context, conn *websocket.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

func newNonce() string {
	b := make([]byte, nonceSize)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func control(sub *registries.Subscription, live *liveness, data []byte) {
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
		live.pong()
	}
}

type liveness struct {
	timeout time.Duration
	timer   *time.Timer
}

func newLiveness(conn *websocket.Conn, timeout time.Duration) *liveness {
	v := &liveness{timeout: timeout}
	if timeout > 0 {
		v.timer = time.AfterFunc(timeout, func() {
			_ = conn.Close(websocket.StatusPolicyViolation, "pong timeout")
		})
	}
	return v
}

func (v *liveness) pong() {
	if v.timer != nil {
		v.timer.Reset(v.timeout)
	}
}

func (v *liveness) stop() {
	if v.timer != nil {
		v.timer.Stop()
	}
}
