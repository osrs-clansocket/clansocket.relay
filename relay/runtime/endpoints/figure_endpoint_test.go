package endpoints

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/emitters"
	"relay/runtime/fixtures"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/reporters"
	"relay/runtime/signals"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

func newStats(burst float64, readers int) *Stats {
	pulse := signals.NewPulse()
	reporter := reporters.New(reporters.Sources{
		Facts:       types.RelayFacts{Version: "test"},
		Batches:     counters.NewBatch(pulse, nil),
		Sockets:     counters.NewSocket(pulse),
		Streams:     counters.NewSubscriber(pulse),
		Consents:    counters.NewConsent(pulse),
		Commands:    counters.NewCommand(pulse),
		Sessions:    registries.NewSessions(),
		Subscribers: registries.NewSubscribers(),
		Revocations: state.NewRevocations(),
	})
	return NewStats(StatsConfig{Limiter: throttling.NewKeyedLimiter(burst, 0.001, time.Minute)}, emitters.New(reporter, pulse, time.Second, readers))
}

func serveStats(t *testing.T, burst float64, readers int) *httptest.Server {
	t.Helper()
	stats := newStats(burst, readers)
	mux := http.NewServeMux()
	mux.Handle("GET /v1/stats", stats.Snapshot())
	mux.Handle("GET /v1/stats/stream", stats.Stream())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func get(ctx context.Context, t *testing.T, url string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	return resp
}

func TestStatsAnswersTheSnapshotAsJSON(t *testing.T) {
	srv := serveStats(t, 10, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := get(ctx, t, srv.URL+"/v1/stats")
	defer fixtures.Drain(resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("the stats route answered %d %q with CORS %q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Access-Control-Allow-Origin"))
	}
	var snap types.Stats
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil || snap.Schema != types.StatsSchema || snap.Relay.Version != "test" {
		t.Fatalf("the stats body decoded as %+v (%v)", snap, err)
	}
}

func TestStatsStreamOpensWithASnapshotFrame(t *testing.T) {
	srv := serveStats(t, 10, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := get(ctx, t, srv.URL+"/v1/stats/stream")
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("the stream answered %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(resp.Body)
	if !lines.Scan() || lines.Text() != "event: stats" {
		t.Fatalf("the stream opened with %q, want an event line", lines.Text())
	}
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "data: {") {
		t.Fatalf("the stream sent %q, want a data line with the snapshot", lines.Text())
	}
}

func TestStatsStreamSendsItsSignOfLifeAsAnEventTheScriptReceives(t *testing.T) {
	stats := newStats(10, 4)
	stats.cfg.Keepalive = 20 * time.Millisecond
	srv := httptest.NewServer(stats.Stream())
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := get(ctx, t, srv.URL)
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		if lines.Text() != "event: alive" {
			continue
		}
		if !lines.Scan() || lines.Text() != "data: {}" {
			t.Fatalf("the sign of life carried %q, want an empty data object", lines.Text())
		}
		return
	}
	t.Fatalf("the stream sent no named sign of life before it ended: %v", lines.Err())
}

func openStream(ctx context.Context, t *testing.T, url, forwarded string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	if resp.StatusCode == http.StatusOK {
		lines := bufio.NewScanner(resp.Body)
		if !lines.Scan() {
			t.Fatalf("the stream sent no first line: %v", lines.Err())
		}
	}
	return resp
}

func TestOneAddressHoldsABoundedNumberOfStatsReaders(t *testing.T) {
	stats := newStats(1000, 8)
	stats.cfg.PerAddress = 2
	stats.cfg.TrustForwarded = true
	srv := httptest.NewServer(stats.Stream())
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first := openStream(ctx, t, srv.URL, "203.0.113.1")
	second := openStream(ctx, t, srv.URL, "203.0.113.1")
	third := openStream(ctx, t, srv.URL, "203.0.113.1")
	other := openStream(ctx, t, srv.URL, "203.0.113.2")
	defer func() { _ = second.Body.Close() }()
	defer func() { _ = other.Body.Close() }()
	fixtures.Drain(third)
	if first.StatusCode != http.StatusOK || second.StatusCode != http.StatusOK || third.StatusCode != http.StatusTooManyRequests || other.StatusCode != http.StatusOK {
		t.Fatalf("the streams answered %d, %d, %d and %d from another address, want 200, 200, 429, 200", first.StatusCode, second.StatusCode, third.StatusCode, other.StatusCode)
	}
	_ = first.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		again := openStream(ctx, t, srv.URL, "203.0.113.1")
		if again.StatusCode == http.StatusOK {
			_ = again.Body.Close()
			return
		}
		fixtures.Drain(again)
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("a closed stream left its address at the bound")
}

func TestStatsIsRateLimitedPerAddress(t *testing.T) {
	srv := serveStats(t, 2, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	statuses := make([]int, 0, 3)
	for i := 0; i < 3; i++ {
		resp := get(ctx, t, srv.URL+"/v1/stats")
		statuses = append(statuses, resp.StatusCode)
		fixtures.Drain(resp)
	}
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusOK || statuses[2] != http.StatusTooManyRequests {
		t.Fatalf("three reads answered %v, want 200, 200, 429", statuses)
	}
}

func TestBadgeShowsTheRelayAndTheWatchdogUptime(t *testing.T) {
	pulse := signals.NewPulse()
	reporter := reporters.New(reporters.Sources{
		Facts:       types.RelayFacts{Version: "test"},
		Batches:     counters.NewBatch(pulse, nil),
		Sockets:     counters.NewSocket(pulse),
		Streams:     counters.NewSubscriber(pulse),
		Consents:    counters.NewConsent(pulse),
		Commands:    counters.NewCommand(pulse),
		Sessions:    registries.NewSessions(),
		Subscribers: registries.NewSubscribers(),
		Revocations: state.NewRevocations(),
	})
	stats := NewStats(StatsConfig{Limiter: throttling.NewKeyedLimiter(10, 1, time.Minute)}, emitters.New(reporter, pulse, time.Second, 1))
	for _, c := range []struct {
		uptime readers.UptimeSource
		want   string
	}{
		{nil, "online · 0 plugins"},
		{func(string) (float64, bool) { return 0.9875, true }, "98.75% 24h"},
	} {
		rec := httptest.NewRecorder()
		stats.Badge(c.uptime).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/status.svg", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("the badge answered %d %q: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		if got := rec.Header().Get("Cross-Origin-Resource-Policy"); got != "cross-origin" {
			t.Errorf("the badge sent Cross-Origin-Resource-Policy %q, want cross-origin", got)
		}
	}
}

func TestStatsStreamRefusesReadersPastTheCap(t *testing.T) {
	srv := serveStats(t, 10, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first := get(ctx, t, srv.URL+"/v1/stats/stream")
	defer func() { _ = first.Body.Close() }()
	second := get(ctx, t, srv.URL+"/v1/stats/stream")
	defer fixtures.Drain(second)
	if second.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a reader past the cap answered %d, want 503", second.StatusCode)
	}
}
