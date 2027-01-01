package listeners

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/generators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/schedulers"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

type ConsumerConfig struct {
	Buffer         int
	ReadLimit      int64
	AuthTimeout    time.Duration
	PingInterval   time.Duration
	PongTimeout    time.Duration
	Unproven       *throttling.AccountCap
	Failures       *throttling.KeyedLimiter
	TrustForwarded bool
	Lines          *registries.Connections
	Sessions       *registries.Sessions
}

type StreamCounters interface {
	Opened()
	Authenticated()
	AuthFailed(reason string)
	Closed(cause constants.Cause, lived time.Duration)
	Received(bytes int, now time.Time)
	Sent(bytes int, now time.Time)
	Delivered(now time.Time)
	Pinged(rtt time.Duration, now time.Time)
}

type ConsumerListener struct {
	cfg         ConsumerConfig
	authority   *policies.GrantAuthority
	revocations *state.Revocations
	subscribers *registries.Subscribers
	counters    StreamCounters
}

func NewConsumerListener(cfg ConsumerConfig, authority *policies.GrantAuthority, revocations *state.Revocations, subscribers *registries.Subscribers, counters StreamCounters) *ConsumerListener {
	return &ConsumerListener{cfg: cfg, authority: authority, revocations: revocations, subscribers: subscribers, counters: counters}
}

func (l *ConsumerListener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := readers.AudienceKey(r)
	if key == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	client := readers.ClientIP(r, l.cfg.TrustForwarded)
	if l.cfg.Failures != nil && !l.cfg.Failures.Ready(client, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	release := func() {}
	if l.cfg.Unproven != nil {
		freed, ok := l.cfg.Unproven.Held(client)
		if !ok {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		release = freed
	}
	defer release()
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
	conn.SetReadLimit(l.cfg.ReadLimit)
	defer func() { _ = conn.CloseNow() }()

	l.run(r.Context(), &stream{conn: conn, wire: wire, opened: time.Now(), client: client, freed: release, proven: proved}, key)
}

func (l *ConsumerListener) Prune(now time.Time) {
	if l.cfg.Failures != nil {
		l.cfg.Failures.Prune(now)
	}
}

type stream struct {
	conn    *websocket.Conn
	wire    *adapters.Connection
	closing state.Closing
	opened  time.Time
	client  string
	freed   func()
	proven  func()
}

func (l *ConsumerListener) failed(s *stream) {
	if l.cfg.Failures != nil {
		l.cfg.Failures.Allow(s.client, time.Now())
	}
}

func (l *ConsumerListener) run(parent context.Context, s *stream, key string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	l.counters.Opened()
	defer l.closed(s)

	grant, grantID, ok := l.authenticate(ctx, s, key)
	if !ok {
		return
	}
	l.counters.Authenticated()

	sub := state.NewSubscription(generators.NewID(time.Now()), key, nil, l.cfg.Buffer)
	sub.GrantID = grantID
	sub.Consumer = base64.RawURLEncoding.EncodeToString(grant.ConsumerKey)
	sub.OpenedAt, sub.ExpiresAt = s.opened, grant.ExpiresAt
	run := l.subscribed(s, sub)
	if l.cfg.Sessions != nil {
		l.cfg.Sessions.AskState(registries.Address{Key: key, GrantID: grantID}, time.Now())
	}
	s.proven()
	run(ctx)
}

func (l *ConsumerListener) subscribed(s *stream, sub *state.Subscription) func(context.Context) {
	line := registries.NewSubscriberLine(s.wire, sub)
	l.subscribers.Subscribe(sub)
	l.cfg.Lines.Open(line)
	return func(ctx context.Context) {
		defer l.subscribers.Unsubscribe(sub.ClanID, sub.ID)
		defer l.cfg.Lines.Close(line)
		l.serve(ctx, s, line)
	}
}

func (l *ConsumerListener) serve(ctx context.Context, s *stream, line *registries.Line) {
	sub := line.Subscriber
	go l.write(ctx, s, line)
	go schedulers.Heartbeat{
		Interval:  l.cfg.PingInterval,
		Timeout:   l.cfg.PongTimeout,
		CloseCode: constants.ClosePongTimeout,
		Pinged:    l.counters.Pinged,
	}.Run(ctx, s.conn, &s.closing)
	go closeOnEnd(ctx, s, sub)

	for {
		_, data, err := s.conn.Read(ctx)
		if err != nil {
			s.closing.Mark(rules.PeerCause(err))
			return
		}
		l.counters.Received(len(data), time.Now())
		control(sub, data)
	}
}

func closeOnEnd(ctx context.Context, s *stream, sub *state.Subscription) {
	expired, stop := sub.Expiry(time.Now())
	defer stop()
	select {
	case <-sub.Ended():
		s.closing.Mark(constants.CauseGrantRevoked)
		_ = s.conn.Close(websocket.StatusPolicyViolation, "grant revoked")
	case <-expired:
		s.closing.Mark(constants.CauseGrantExpired)
		_ = s.conn.Close(websocket.StatusPolicyViolation, "grant expired")
	case <-ctx.Done():
	}
}

func (l *ConsumerListener) delivered(ctx context.Context, s *stream, t types.Tagged) bool {
	now := time.Now()
	frame := map[string]any{
		constants.FieldType:        constants.TypeEvent,
		constants.FieldEvent:       t.EventType,
		constants.FieldID:          generators.NewID(now),
		constants.FieldAccountHash: t.AccountHash,
		constants.FieldData:        t.Body,
	}
	if err := l.writeFrame(ctx, s, frame); err != nil {
		return false
	}
	l.counters.Delivered(now)
	return true
}

func (l *ConsumerListener) send(ctx context.Context, s *stream, v any) {
	_ = l.writeFrame(ctx, s, v)
}

func (l *ConsumerListener) readJSON(ctx context.Context, s *stream, v any) bool {
	_, data, err := s.conn.Read(ctx)
	if err != nil {
		return false
	}
	l.counters.Received(len(data), time.Now())
	return json.Unmarshal(data, v) == nil
}

func (l *ConsumerListener) writeFrame(ctx context.Context, s *stream, v any) error {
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

func control(sub *state.Subscription, data []byte) {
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
	}
}
