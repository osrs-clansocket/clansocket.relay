package listeners

import (
	"context"
	"os"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/registries"
	"relay/runtime/state"
)

func (l *SocketListener) Take(held types.SessionState, file *os.File, rest []byte) (func(context.Context), error) {
	conn, wire, err := adapters.Receive(file, rest)
	if err != nil {
		return nil, err
	}
	sess, err := state.SessionOf(held, make(chan types.Frame, commandBuffer), func() { _ = conn.CloseNow() })
	if err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	if hash, _ := sess.Account(); hash != "" {
		l.cap.Take(hash)
	}
	return l.opened(conn, wire, sess), nil
}

func (l *SocketListener) Marks() []types.BatchMark {
	return l.batches.State()
}

func (l *SocketListener) TakeMarks(held []types.BatchMark) {
	l.batches.Take(held)
}

func (l *ConsumerListener) Take(held types.SubscriberState, file *os.File, rest []byte) (func(context.Context), error) {
	conn, wire, err := adapters.Receive(file, rest)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(l.cfg.ReadLimit)
	s := &stream{conn: conn, wire: wire, opened: held.OpenedAt}
	run := l.subscribed(s, state.SubscriptionOf(held, l.cfg.Buffer))
	return func(parent context.Context) {
		ctx, cancel := context.WithCancel(parent)
		defer cancel()
		defer func() { _ = conn.CloseNow() }()
		defer l.closed(s)
		run(ctx)
	}, nil
}

func (l *ConsumerListener) closed(s *stream) {
	if !s.wire.IsGiven() {
		l.counters.Closed(s.closing.Or(constants.CauseConnectionLost), time.Since(s.opened))
	}
}

func (l *SocketListener) write(ctx context.Context, conn *websocket.Conn, line *registries.Line) {
	written(ctx, line, line.Session.Out, func(f types.Frame) bool { return l.written(ctx, conn, f) })
}

func (l *ConsumerListener) write(ctx context.Context, s *stream, line *registries.Line) {
	written(ctx, line, line.Subscriber.Out, func(t types.Tagged) bool { return l.delivered(ctx, s, t) })
}

func written[T any](ctx context.Context, line *registries.Line, out <-chan T, write func(T) bool) {
	for {
		select {
		case <-ctx.Done():
			return
		case message := <-out:
			if !write(message) {
				return
			}
		case done := <-line.Flushes():
			for len(out) > 0 {
				if !write(<-out) {
					return
				}
			}
			close(done)
		}
	}
}
