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

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/guards"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

type noopSink struct{}

func (noopSink) Forward(types.Tagged) {}

type noopCounters struct{}

func (noopCounters) Accepted(string, string) {}
func (noopCounters) Refused(guards.Reason)   {}
func (noopCounters) Duplicate()              {}
func (noopCounters) Throttled()              {}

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

func TestDeliveredCommandReachesTheSocket(t *testing.T) {
	sessions := stores.NewSessions()
	l := New(Config{
		Freshness:      time.Minute,
		DedupWindow:    time.Minute,
		BucketSize:     100,
		BucketRefill:   100,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}, sessions, noopSink{}, noopCounters{}, nil, nil)

	srv := httptest.NewServer(l)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	waitFor(t, func() bool { return sessions.Count() == 1 })

	if sent := sessions.Deliver("", factories.Broadcast("hi clan")); sent != 1 {
		t.Fatalf("the command was delivered to %d sockets, want 1", sent)
	}

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("the socket received nothing: %v", err)
	}

	var frame types.Frame
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("the delivered bytes are not a frame: %v", err)
	}
	if frame.Type != constants.TypeBroadcast {
		t.Fatalf("the socket received a %q frame, want %q", frame.Type, constants.TypeBroadcast)
	}
}

func TestIdentityAuthenticatesAndWelcomes(t *testing.T) {
	sessions := stores.NewSessions()

	l := New(Config{
		Freshness:      time.Minute,
		DedupWindow:    time.Minute,
		BucketSize:     100,
		BucketRefill:   100,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}, sessions, noopSink{}, noopCounters{}, nil, nil)

	srv := httptest.NewServer(l)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	waitFor(t, func() bool { return sessions.Count() == 1 })

	envelope := `{"seq":1,"tick":1,"events":[{"type":"identity","rsn":"Zezima","accountHash":"abc-123","clanName":"Varietyz"}]}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(envelope)); err != nil {
		t.Fatalf("the identity envelope could not be sent: %v", err)
	}

	welcome := readFrame(ctx, t, conn)
	if welcome.Type != constants.TypeWelcome {
		t.Fatalf("the first frame was %q, want %q", welcome.Type, constants.TypeWelcome)
	}

	ok := readFrame(ctx, t, conn)
	if ok.Type != constants.TypeIdentityOK {
		t.Fatalf("the second frame was %q, want %q", ok.Type, constants.TypeIdentityOK)
	}

	var sess *stores.Session
	waitFor(t, func() bool {
		for _, s := range sessions.ForClan("varietyz") {
			sess = s
			return true
		}
		return false
	})
	if !sess.Authenticated {
		t.Fatal("the session resolved a clan but was not marked authenticated")
	}
	if id, verified := sess.Clan(); id != "varietyz" || !verified {
		t.Fatalf("the session clan resolved to (%q, %t), want (varietyz, true)", id, verified)
	}
}

func readFrame(ctx context.Context, t *testing.T, conn *websocket.Conn) types.Frame {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("the socket received nothing: %v", err)
	}
	var frame types.Frame
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("the delivered bytes are not a frame: %v", err)
	}
	return frame
}

type claimCall struct {
	id   int64
	clan string
	rank string
}

type fakeClaimSink struct {
	mu    sync.Mutex
	calls []claimCall
}

func (f *fakeClaimSink) Complete(id int64, respondingClan, rank string, _ time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, claimCall{id: id, clan: respondingClan, rank: rank})
	return true
}

func (f *fakeClaimSink) last() (claimCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return claimCall{}, false
	}
	return f.calls[len(f.calls)-1], true
}

func TestClaimResponseReachesTheNotary(t *testing.T) {
	sessions := stores.NewSessions()
	claims := &fakeClaimSink{}
	l := New(Config{
		Freshness:      time.Minute,
		DedupWindow:    time.Minute,
		BucketSize:     100,
		BucketRefill:   100,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}, sessions, noopSink{}, noopCounters{}, claims, nil)

	srv := httptest.NewServer(l)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	waitFor(t, func() bool { return sessions.Count() == 1 })

	identity := `{"seq":1,"tick":1,"events":[{"type":"identity","rsn":"Bane","accountHash":"h-1","clanName":"Varietyz","clanRank":"Owner"}]}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(identity)); err != nil {
		t.Fatalf("the identity envelope could not be sent: %v", err)
	}

	response := `{"type":"claim_consent_response","requestId":7,"action":"confirm"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(response)); err != nil {
		t.Fatalf("the claim response could not be sent: %v", err)
	}

	waitFor(t, func() bool { _, ok := claims.last(); return ok })
	call, _ := claims.last()
	if call.id != 7 || call.clan != "varietyz" || call.rank != "Owner" {
		t.Fatalf("the notary was completed with %+v, want {7 varietyz Owner}", call)
	}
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

func (f *fakeVerifySink) last() (verifyCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return verifyCall{}, false
	}
	return f.calls[len(f.calls)-1], true
}

func TestVerifyResponseReachesTheVerifier(t *testing.T) {
	sessions := stores.NewSessions()
	verifies := &fakeVerifySink{}
	l := New(Config{
		Freshness:      time.Minute,
		DedupWindow:    time.Minute,
		BucketSize:     100,
		BucketRefill:   100,
		SocketsPerHash: 4,
		ReadLimit:      1 << 20,
	}, sessions, noopSink{}, noopCounters{}, nil, verifies)

	srv := httptest.NewServer(l)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("the plugin socket could not connect: %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	waitFor(t, func() bool { return sessions.Count() == 1 })

	identity := `{"seq":1,"tick":1,"events":[{"type":"identity","rsn":"Bane","accountHash":"h-1","clanName":"Varietyz"}]}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(identity)); err != nil {
		t.Fatalf("the identity envelope could not be sent: %v", err)
	}

	response := `{"type":"rsn_verify_response","requestId":11,"action":"confirm"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(response)); err != nil {
		t.Fatalf("the verify response could not be sent: %v", err)
	}

	waitFor(t, func() bool { _, ok := verifies.last(); return ok })
	call, _ := verifies.last()
	if call.id != 11 || call.clan != "varietyz" || call.rsn != "Bane" || call.accountHash != "h-1" {
		t.Fatalf("the verifier was completed with %+v, want {11 varietyz Bane h-1}", call)
	}
}
