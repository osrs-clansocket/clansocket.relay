package schedulers

import (
	"context"
	"errors"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/runtime/state"
)

type Heartbeat struct {
	Interval  time.Duration
	Timeout   time.Duration
	CloseCode websocket.StatusCode
	Pinged    func(rtt time.Duration, now time.Time)
}

func (h Heartbeat) Run(ctx context.Context, conn *websocket.Conn, closing *state.Closing) {
	if h.Interval <= 0 {
		return
	}
	ticker := time.NewTicker(h.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, h.Timeout)
			sent := time.Now()
			err := conn.Ping(pingCtx)
			cancel()
			if err == nil {
				answered := time.Now()
				h.Pinged(answered.Sub(sent), answered)
				continue
			}
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				closing.Mark(constants.CausePongTimeout)
				_ = conn.Close(h.CloseCode, constants.ReasonPongTimeout)
			}
			return
		}
	}
}
