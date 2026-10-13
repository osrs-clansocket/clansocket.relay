package listeners

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/emitters"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/delivery/reporters"
	deliverytypes "clansocket-go-app/internal/delivery/types"
	identitystores "clansocket-go-app/internal/identity/stores"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
)

func newStats(burst float64, readers int) *Stats {
	pulse := ingestcounters.NewPulse()
	reporter := reporters.New(reporters.Sources{
		Facts:       deliverytypes.RelayFacts{Version: "test"},
		Batches:     ingestcounters.NewBatch(pulse, nil),
		Sockets:     ingestcounters.NewSocket(pulse),
		Streams:     counters.NewSubscriber(pulse),
		Consents:    counters.NewConsent(pulse),
		Commands:    counters.NewCommand(pulse),
		Sessions:    ingeststores.NewSessions(),
		Subscribers: registries.NewSubscribers(),
		Revocations: identitystores.NewRevocations(),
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
	defer drain(resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("the stats route answered %d %q with CORS %q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Access-Control-Allow-Origin"))
	}
	var snap deliverytypes.Stats
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil || snap.Schema != deliverytypes.StatsSchema || snap.Relay.Version != "test" {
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

func TestStatsIsRateLimitedPerAddress(t *testing.T) {
	srv := serveStats(t, 2, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	statuses := make([]int, 0, 3)
	for i := 0; i < 3; i++ {
		resp := get(ctx, t, srv.URL+"/v1/stats")
		statuses = append(statuses, resp.StatusCode)
		drain(resp)
	}
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusOK || statuses[2] != http.StatusTooManyRequests {
		t.Fatalf("three reads answered %v, want 200, 200, 429", statuses)
	}
}

func TestHistoryIsForwardedToTheWatchdog(t *testing.T) {
	watchdog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get(ClientHeader) != "127.0.0.1" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		_, _ = w.Write([]byte(`{"schema":1,"range":"` + r.URL.Query().Get("range") + `"}`))
	}))
	t.Cleanup(watchdog.Close)
	target, err := url.Parse(watchdog.URL)
	if err != nil {
		t.Fatalf("the watchdog address does not parse: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /v1/history", newStats(10, 1).History(target))
	relay := httptest.NewServer(mux)
	t.Cleanup(relay.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, relay.URL+"/v1/history?range=7d", nil)
	if err != nil {
		t.Fatalf("could not build the request: %v", err)
	}
	req.Header.Set("Cookie", "session=private")
	req.Header.Set(ClientHeader, "198.51.100.7")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	defer drain(resp)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != `{"schema":1,"range":"7d"}` {
		t.Fatalf("the forwarded history answered %d %s", resp.StatusCode, body)
	}
}

func TestHistoryAnswersBadGatewayWhileTheWatchdogIsDown(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	target, _ := url.Parse(closed.URL)
	closed.Close()
	mux := http.NewServeMux()
	mux.Handle("GET /v1/history", newStats(10, 1).History(target))
	relay := httptest.NewServer(mux)
	t.Cleanup(relay.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp := get(ctx, t, relay.URL+"/v1/history")
	defer drain(resp)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("a down watchdog answered %d, want 502", resp.StatusCode)
	}
}

func TestHistoryIsRateLimitedPerAddress(t *testing.T) {
	watchdog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"schema":1}`))
	}))
	t.Cleanup(watchdog.Close)
	target, _ := url.Parse(watchdog.URL)
	mux := http.NewServeMux()
	mux.Handle("GET /v1/history", newStats(1, 1).History(target))
	relay := httptest.NewServer(mux)
	t.Cleanup(relay.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	statuses := make([]int, 0, 2)
	for i := 0; i < 2; i++ {
		resp := get(ctx, t, relay.URL+"/v1/history")
		statuses = append(statuses, resp.StatusCode)
		drain(resp)
	}
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusTooManyRequests {
		t.Fatalf("two history reads answered %v, want 200, 429", statuses)
	}
}

func TestBadgeShowsTheRelayAndTheWatchdogUptime(t *testing.T) {
	pulse := ingestcounters.NewPulse()
	reporter := reporters.New(reporters.Sources{
		Facts:       deliverytypes.RelayFacts{Version: "test"},
		Batches:     ingestcounters.NewBatch(pulse, nil),
		Sockets:     ingestcounters.NewSocket(pulse),
		Streams:     counters.NewSubscriber(pulse),
		Consents:    counters.NewConsent(pulse),
		Commands:    counters.NewCommand(pulse),
		Sessions:    ingeststores.NewSessions(),
		Subscribers: registries.NewSubscribers(),
		Revocations: identitystores.NewRevocations(),
	})
	stats := NewStats(StatsConfig{Limiter: throttling.NewKeyedLimiter(10, 1, time.Minute)}, emitters.New(reporter, pulse, time.Second, 1))
	for _, c := range []struct {
		uptime UptimeSource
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
	defer drain(second)
	if second.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a reader past the cap answered %d, want 503", second.StatusCode)
	}
}
