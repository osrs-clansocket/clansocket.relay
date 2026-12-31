package endpoints

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"relay/core/constants"
	"relay/runtime/fixtures"
)

func TestHistoryIsForwardedToTheWatchdog(t *testing.T) {
	watchdog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get(constants.HeaderClient) != "127.0.0.1" {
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
	req.Header.Set(constants.HeaderClient, "198.51.100.7")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	defer fixtures.Drain(resp)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("the forwarded history could not be read: %v", err)
	}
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
	defer fixtures.Drain(resp)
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
		fixtures.Drain(resp)
	}
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusTooManyRequests {
		t.Fatalf("two history reads answered %v, want 200, 429", statuses)
	}
}
