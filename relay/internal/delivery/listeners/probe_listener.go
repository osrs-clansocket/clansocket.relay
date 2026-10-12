package listeners

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

const (
	probeTimeout = 5 * time.Second
	ClientHeader = "X-Clansocket-Client"
)

func WatchdogUptime(watchdog *url.URL) UptimeSource {
	client := &http.Client{Timeout: probeTimeout}
	day := watchdog.JoinPath("/v1/history")
	day.RawQuery = url.Values{"range": {"24h"}}.Encode()
	return func(caller string) (float64, bool) {
		req, err := http.NewRequest(http.MethodGet, day.String(), nil)
		if err != nil {
			return 0, false
		}
		req.Header.Set(ClientHeader, caller)
		resp, err := client.Do(req)
		if err != nil {
			return 0, false
		}
		defer func() { _ = resp.Body.Close() }()
		var history struct {
			Uptime *float64 `json:"uptime"`
		}
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&history) != nil || history.Uptime == nil {
			return 0, false
		}
		return *history.Uptime, true
	}
}

func (s *Stats) History(watchdog *url.URL) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(watchdog)
	proxy.Transport = &http.Transport{ResponseHeaderTimeout: probeTimeout}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		readOnlyHeaders(w)
		w.WriteHeader(http.StatusBadGateway)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(r) {
			readOnlyHeaders(w)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		r.Header.Del("Cookie")
		r.Header.Del("Authorization")
		r.Header.Set(ClientHeader, s.client(r))
		proxy.ServeHTTP(w, r)
	})
}
