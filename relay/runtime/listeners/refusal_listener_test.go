package listeners

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
)

func TestAccountChangeClosesTheSocket(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	send(ctx, t, conn, batch(2, identityEvent("h-2", "Other", "Varietyz", "Owner")))
	if frame := readFlat(ctx, t, conn); frame["reason"] != constants.ReasonAccountChanged {
		t.Fatalf("an account change was answered with %v", frame)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("an account change left the socket open: %v", err)
	}
}

func TestStaleIdentityAsksToReidentify(t *testing.T) {
	cfg := testConfig()
	cfg.Freshness = 20 * time.Millisecond
	h := newHarness(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	time.Sleep(40 * time.Millisecond)
	send(ctx, t, conn, batch(2, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeReidentify {
		t.Fatalf("telemetry on a stale identity was answered with %v, want reidentify", frame)
	}
}

func TestTelemetryBeforeIdentityIsRefused(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, batch(1, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	if frame := readFlat(ctx, t, conn); frame["reason"] != constants.ReasonAuthRequired {
		t.Fatalf("telemetry before identity was answered with %v", frame)
	}
}
