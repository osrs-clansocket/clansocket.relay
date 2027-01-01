package listeners

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/factories"
	"relay/core/predicates"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/throttling"
)

func readPluginWire(t *testing.T) types.Wire {
	t.Helper()
	var w types.Wire
	if err := json.Unmarshal(declarations.Wire(), &w); err != nil {
		t.Fatalf("the plugin wire contract does not parse: %v", err)
	}
	return w
}

type noopCounters struct{}

func (noopCounters) Accepted(string, time.Time)            {}
func (noopCounters) Refused(predicates.Reason)             {}
func (noopCounters) Duplicate()                            {}
func (noopCounters) Throttled()                            {}
func (noopCounters) Opened()                               {}
func (noopCounters) Authenticated()                        {}
func (noopCounters) Closed(constants.Cause, time.Duration) {}
func (noopCounters) Received(int, time.Time)               {}
func (noopCounters) Sent(int, time.Time)                   {}
func (noopCounters) Pinged(time.Duration, time.Time)       {}

type recordingSink struct {
	mu     sync.Mutex
	tagged []types.Tagged
}

func (r *recordingSink) Forward(t types.Tagged) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tagged = append(r.tagged, t)
}

func (r *recordingSink) types() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := make(map[string]int)
	for _, t := range r.tagged {
		seen[t.EventType]++
	}
	return seen
}

type harness struct {
	sessions *registries.Sessions
	sink     *recordingSink
	claims   *fakeClaimSink
	verifies *fakeVerifySink
	data     *fakeDataSink
	url      string
}

func testConfig() SocketConfig {
	return SocketConfig{
		Freshness:      time.Minute,
		UnauthedBurst:  1000,
		UnauthedRefill: 1000,
		AuthedBurst:    1000,
		AuthedRefill:   1000,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}
}

func newHarness(t *testing.T, cfg SocketConfig) *harness {
	t.Helper()
	h := &harness{sessions: registries.NewSessions(), sink: &recordingSink{}, claims: &fakeClaimSink{}, verifies: &fakeVerifySink{}, data: &fakeDataSink{}}
	srv := httptest.NewServer(NewSocketListener(cfg, h.sessions, h.sink, noopCounters{}, noopCounters{}, Consents{Claims: h.claims, Verifies: h.verifies, Data: h.data}))
	t.Cleanup(srv.Close)
	h.url = "ws" + strings.TrimPrefix(srv.URL, "http")
	return h
}

func (h *harness) dial(ctx context.Context, t *testing.T) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, h.url, nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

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

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the condition was not met before the deadline")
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

func TestSocketCountsItsLifecycle(t *testing.T) {
	pulse := signals.NewPulse()
	sockets := counters.NewSocket(pulse)
	srv := httptest.NewServer(NewSocketListener(testConfig(), registries.NewSessions(), &recordingSink{}, counters.NewBatch(pulse, nil), sockets, Consents{}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	send(ctx, t, conn, map[string]any{"type": "hello", "protocolVersion": constants.ProtocolVersion + 1})
	readFlat(ctx, t, conn)
	_, _, _ = conn.Read(ctx)

	waitFor(t, func() bool { return len(sockets.Read(time.Now().Unix()).Disconnects) == 1 })
	r := sockets.Read(time.Now().Unix() + 1)
	if r.Connections != 1 || r.Disconnects[string(constants.CauseProtocolMismatch)] != 1 {
		t.Fatalf("the socket counted %d connections and disconnects %v, want 1 protocol mismatch", r.Connections, r.Disconnects)
	}
	if r.BytesIn == 0 || r.BytesOut == 0 {
		t.Fatalf("the socket counted %d bytes in and %d out, want both above 0", r.BytesIn, r.BytesOut)
	}
}

func TestSilentSocketClosesOnIdentityTimeout(t *testing.T) {
	cfg := testConfig()
	cfg.IdentityTimeout = 50 * time.Millisecond
	h := newHarness(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)

	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("a socket that never identified was not closed: %v", err)
	}
}

func TestPruningReachesTheMarksAndTheLimiterOfNewSockets(t *testing.T) {
	const address = "192.0.2.1"
	cfg := testConfig()
	cfg.UpgradeLimiter = throttling.NewAddressLimiter(1, 0, time.Second)
	l := NewSocketListener(cfg, registries.NewSessions(), &recordingSink{}, noopCounters{}, noopCounters{}, Consents{})
	now := time.Now()
	l.batches.Judge("account", "run", 1, now, func() bool { return true })
	if !cfg.UpgradeLimiter.Allow(address, now) || cfg.UpgradeLimiter.Allow(address, now) {
		t.Fatal("the limiter did not hold the address at its burst of 1")
	}

	later := now.Add(constants.BatchWindow + time.Second)
	l.Prune(later)
	if held := l.batches.Count(); held != 0 {
		t.Errorf("%d delivery marks outlived the pruning", held)
	}
	if !cfg.UpgradeLimiter.Allow(address, later) {
		t.Error("the spent bucket of an idle address outlived the pruning")
	}

	cfg.UpgradeLimiter = nil
	NewSocketListener(cfg, registries.NewSessions(), &recordingSink{}, noopCounters{}, noopCounters{}, Consents{}).Prune(later)
}
