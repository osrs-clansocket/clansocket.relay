package listeners

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/guards"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

type pluginMessage struct {
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

type pluginWire struct {
	Sends  []pluginMessage `json:"sends"`
	Events []pluginMessage `json:"events"`
}

func readPluginWire(t *testing.T) pluginWire {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "contract", "plugin-wire.generated.json"))
	if err != nil {
		t.Fatalf("the plugin wire contract is unreadable: %v", err)
	}
	var w pluginWire
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatalf("the plugin wire contract does not parse: %v", err)
	}
	return w
}

type noopCounters struct{}

func (noopCounters) Accepted(string, time.Time)           {}
func (noopCounters) Refused(guards.Reason)                {}
func (noopCounters) Duplicate()                           {}
func (noopCounters) Throttled()                           {}
func (noopCounters) Opened()                              {}
func (noopCounters) Authenticated()                       {}
func (noopCounters) Closed(counters.Cause, time.Duration) {}
func (noopCounters) Received(int, time.Time)              {}
func (noopCounters) Sent(int, time.Time)                  {}
func (noopCounters) Pinged(time.Duration)                 {}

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

type claimCall struct {
	id        int64
	clan      string
	confirmer types.Confirmer
}

type fakeClaimSink struct {
	mu    sync.Mutex
	calls []claimCall
}

func (f *fakeClaimSink) Complete(id int64, respondingClan string, confirmer types.Confirmer, _ time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, claimCall{id: id, clan: respondingClan, confirmer: confirmer})
	return true
}

func (f *fakeClaimSink) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type verifyCall struct {
	id          int64
	clan        string
	rsn         string
	accountHash string
}

type fakeVerifySink struct {
	mu    sync.Mutex
	calls []verifyCall
}

func (f *fakeVerifySink) Complete(id int64, respondingClan, rsn, accountHash string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, verifyCall{id: id, clan: respondingClan, rsn: rsn, accountHash: accountHash})
	return true
}

func (f *fakeVerifySink) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type dataCall struct {
	id          int64
	clan        string
	accountHash string
	action      string
	switchName  string
	event       string
}

type fakeDataSink struct {
	mu        sync.Mutex
	responses []dataCall
	items     []dataCall
	gone      []string
}

func (f *fakeDataSink) Respond(id int64, clanID, accountHash, action string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses = append(f.responses, dataCall{id: id, clan: clanID, accountHash: accountHash, action: action})
	return true
}

func (f *fakeDataSink) Collect(id int64, clanID, accountHash, switchName string, event json.RawMessage) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, dataCall{id: id, clan: clanID, accountHash: accountHash, switchName: switchName, event: string(event)})
	return true
}

func (f *fakeDataSink) Gone(accountHash string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gone = append(f.gone, accountHash)
}

func (f *fakeDataSink) counts() (int, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.responses), len(f.items), len(f.gone)
}

type harness struct {
	sessions *stores.Sessions
	sink     *recordingSink
	claims   *fakeClaimSink
	verifies *fakeVerifySink
	data     *fakeDataSink
	url      string
}

func testConfig() Config {
	return Config{
		Freshness:      time.Minute,
		UnauthedBurst:  1000,
		UnauthedRefill: 1000,
		AuthedBurst:    1000,
		AuthedRefill:   1000,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}
}

func newHarness(t *testing.T, cfg Config) *harness {
	t.Helper()
	h := &harness{sessions: stores.NewSessions(), sink: &recordingSink{}, claims: &fakeClaimSink{}, verifies: &fakeVerifySink{}, data: &fakeDataSink{}}
	srv := httptest.NewServer(New(cfg, h.sessions, h.sink, noopCounters{}, noopCounters{}, Consents{Claims: h.claims, Verifies: h.verifies, Data: h.data}))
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
	if ok := readFlat(ctx, t, conn); ok["type"] != constants.TypeIdentityOK {
		t.Fatalf("the identity batch was answered with %v, want identity_ok", ok)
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

func TestSocketCountsItsLifecycle(t *testing.T) {
	pulse := counters.NewPulse()
	sockets := counters.NewSocket(pulse)
	srv := httptest.NewServer(New(testConfig(), stores.NewSessions(), &recordingSink{}, counters.NewBatch(pulse, nil), sockets, Consents{}))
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
	if r.Connections != 1 || r.Disconnects[string(counters.CauseProtocolMismatch)] != 1 {
		t.Fatalf("the socket counted %d connections and disconnects %v, want 1 protocol mismatch", r.Connections, r.Disconnects)
	}
	if r.BytesIn == 0 || r.BytesOut == 0 {
		t.Fatalf("the socket counted %d bytes in and %d out, want both above 0", r.BytesIn, r.BytesOut)
	}
}

func TestEveryPluginEventReachesTheClanStream(t *testing.T) {
	wire := readPluginWire(t)
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	events := make([]map[string]any, 0, len(wire.Events))
	for i, ev := range wire.Events {
		if ev.Type == constants.TypeIdentity {
			events = append(events, identityEvent("h-1", "Bane", "Varietyz", "Owner"))
			continue
		}
		body := map[string]any{"type": ev.Type}
		for _, name := range ev.Fields {
			body[name] = fmt.Sprintf("value-%d-%s", i, name)
		}
		if ev.Type == constants.TypeLoginState {
			body["state"] = constants.StateLoggedIn
		}
		events = append(events, body)
	}
	send(ctx, t, conn, batch(2, events...))

	waitFor(t, func() bool {
		seen := h.sink.types()
		for _, ev := range wire.Events {
			if seen[ev.Type] == 0 {
				return false
			}
		}
		return true
	})
}

func TestEveryPluginSendIsHandled(t *testing.T) {
	checks := map[string]func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn){
		constants.TypeHello: func(context.Context, *testing.T, *harness, *websocket.Conn) {},
		constants.TypeBatch: func(context.Context, *testing.T, *harness, *websocket.Conn) {},
		constants.TypeClaimResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "claim_consent_response", "requestId": 7, "action": "confirm", "clanProof": map[string]any{"roster": []string{"Bane"}}})
			waitFor(t, func() bool { return h.claims.count() == 1 })
			call := h.claims.calls[0]
			if call.id != 7 || call.clan != "varietyz" || call.confirmer.RSN != "Bane" || call.confirmer.ClanRank != "Owner" || string(call.confirmer.ClanProof) != `{"roster":["Bane"]}` {
				t.Fatalf("the claim response reached the notary as %+v", call)
			}
		},
		constants.TypeRSNVerifyResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "rsn_verify_response", "requestId": 11, "action": "confirm", "clanProof": nil})
			waitFor(t, func() bool { return h.verifies.count() == 1 })
			if call := h.verifies.calls[0]; call.id != 11 || call.rsn != "Bane" || call.accountHash != "h-1" {
				t.Fatalf("the verify response reached the verifier as %+v", call)
			}
		},
		constants.TypeClanConfigReq: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "clan_config_request"})
			waitFor(t, func() bool { return h.sink.types()[constants.TypeClanConfigReq] == 1 })
		},
		constants.TypeDataRequestResponse: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "data_request_response", "requestId": 5, "action": "confirm"})
			waitFor(t, func() bool { n, _, _ := h.data.counts(); return n == 1 })
			if call := h.data.responses[0]; call.id != 5 || call.clan != "varietyz" || call.accountHash != "h-1" || call.action != "confirm" {
				t.Fatalf("the data request response reached the registry as %+v", call)
			}
		},
		constants.TypeDataRequestItems: func(ctx context.Context, t *testing.T, h *harness, conn *websocket.Conn) {
			send(ctx, t, conn, map[string]any{"type": "data_request_items", "requestId": 5, "items": []map[string]any{{"switch": "streamBank", "event": map[string]any{"type": "bank_open", "items": []int{}}}}})
			waitFor(t, func() bool { _, n, _ := h.data.counts(); return n == 1 })
			if call := h.data.items[0]; call.id != 5 || call.accountHash != "h-1" || call.switchName != "streamBank" || !strings.Contains(call.event, `"bank_open"`) {
				t.Fatalf("the data request item reached the registry as %+v", call)
			}
			if h.sink.types()["bank_open"] != 0 {
				t.Fatal("a data request item reached the clan stream")
			}
		},
	}

	for _, frame := range readPluginWire(t).Sends {
		check, ok := checks[frame.Type]
		if !ok {
			t.Errorf("the plugin sends %q and the relay has no handling test for it", frame.Type)
			continue
		}
		t.Run(frame.Type, func(t *testing.T) {
			h := newHarness(t, testConfig())
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn := h.dial(ctx, t)
			authenticate(ctx, t, conn)
			check(ctx, t, h, conn)
		})
	}
}

func TestLogoutEndsTheMembersDataRequest(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	send(ctx, t, conn, batch(2, map[string]any{"type": "login_state", "state": constants.StateLoginScreen}))
	waitFor(t, func() bool { _, _, n := h.data.counts(); return n == 1 })
	if h.data.gone[0] != "h-1" {
		t.Fatalf("the logout ended the data request of %q, want h-1", h.data.gone[0])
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

func TestReplayedBatchIsDroppedAndARestartIsAccepted(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": 10, "delta": 10}
	send(ctx, t, conn, batch(5, xp))
	send(ctx, t, conn, batch(5, xp))
	send(ctx, t, conn, batch(1, xp))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 2 })
	time.Sleep(50 * time.Millisecond)
	if got := h.sink.types()["xp_gained"]; got != 2 {
		t.Fatalf("the replayed batch was forwarded: %d xp events, want 2", got)
	}
}

func TestRepeatedSnapshotIsDropped(t *testing.T) {
	h := newHarness(t, testConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := h.dial(ctx, t)
	authenticate(ctx, t, conn)

	stats := map[string]any{"type": "stats", "hash": "s-1", "skills": []int{}}
	send(ctx, t, conn, batch(2, stats))
	send(ctx, t, conn, batch(3, stats))
	send(ctx, t, conn, batch(4, map[string]any{"type": "xp_gained", "skill": "Attack"}))
	waitFor(t, func() bool { return h.sink.types()["xp_gained"] == 1 })
	if got := h.sink.types()["stats"]; got != 1 {
		t.Fatalf("a repeated snapshot was forwarded %d times, want once", got)
	}
}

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
