package listeners

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/factories"
)

func send(ctx context.Context, t *testing.T, conn *websocket.Conn, frame map[string]any) {
	t.Helper()
	data, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("could not marshal the frame: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("the frame could not be sent: %v", err)
	}
}

func readFlat(ctx context.Context, t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("the socket received nothing: %v", err)
	}
	var frame map[string]any
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("the delivered bytes are not a json object: %v", err)
	}
	return frame
}

func identityEvent(accountHash, rsn, clan, rank string) map[string]any {
	return map[string]any{"type": "identity", "rsn": rsn, "accountHash": accountHash, "clanName": clan, "clanRank": rank, "world": 301, "worldTypes": []string{}}
}

func batch(seq int, events ...map[string]any) map[string]any {
	return map[string]any{"type": "batch", "seq": seq, "tick": seq, "events": events}
}

func authenticate(ctx context.Context, t *testing.T, conn *websocket.Conn) {
	t.Helper()
	send(ctx, t, conn, map[string]any{"type": "hello", "protocolVersion": constants.ProtocolVersion, "token": nil})
	if welcome := readFlat(ctx, t, conn); welcome["type"] != constants.TypeWelcome || welcome["sessionId"] == nil {
		t.Fatalf("hello was answered with %v, want a welcome carrying a top-level sessionId", welcome)
	}
	send(ctx, t, conn, batch(1, identityEvent("h-1", "Bane", "Varietyz", "Owner"), map[string]any{"type": "login_state", "state": "LOGGED_IN"}))
	identified, acknowledged := false, false
	for !identified || !acknowledged {
		frame := readFlat(ctx, t, conn)
		switch {
		case frame["type"] == constants.TypeIdentityOK && !identified:
			identified = true
		case frame["type"] == constants.TypeAck && frame["seq"] == float64(1) && !acknowledged:
			acknowledged = true
		default:
			t.Fatalf("the identity batch was answered with %v, want identity_ok and the ack of batch 1", frame)
		}
	}
}

func TestHelloWithAnotherProtocolIsRefused(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, map[string]any{"type": "hello", "protocolVersion": constants.ProtocolVersion + 1})
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeError || !strings.HasPrefix(fmt.Sprint(frame["reason"]), constants.ReasonProtocolPrefix) {
		t.Fatalf("a mismatched hello was answered with %v, want a protocol error", frame)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("a mismatched hello left the socket open: %v", err)
	}
}

func TestUnknownFrameIsAnsweredWithAnError(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	send(ctx, t, conn, map[string]any{"type": "something_new"})
	if frame := readFlat(ctx, t, conn); frame["type"] != constants.TypeError || frame["reason"] != constants.ReasonUnknownType {
		t.Fatalf("an unknown frame was answered with %v", frame)
	}
}

func TestDeliveredFramesAreFlat(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	if sent := h.sessions.Deliver("varietyz", factories.RSNVerifyRequest(3, "OSRS Clans", "Bane", 99)); sent != 1 {
		t.Fatalf("the frame reached %d sockets, want 1", sent)
	}
	frame := readFlat(ctx, t, conn)
	if frame["type"] != constants.TypeRSNVerifyReq || frame["requestId"] != float64(3) || frame["requestedRsn"] != "Bane" || frame["payload"] != nil {
		t.Fatalf("the verify request reached the plugin as %v, want flat fields beside type", frame)
	}
}
