package readers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"relay/core/constants"
)

const UptimeTimeout = 5 * time.Second

type UptimeSource func(caller string) (float64, bool)

func WatchdogUptime(watchdog *url.URL) UptimeSource {
	client := &http.Client{Timeout: UptimeTimeout}
	day := watchdog.JoinPath("/v1/history")
	day.RawQuery = url.Values{"range": {"24h"}}.Encode()
	return func(caller string) (float64, bool) {
		req, err := http.NewRequest(http.MethodGet, day.String(), nil)
		if err != nil {
			return 0, false
		}
		req.Header.Set(constants.HeaderClient, caller)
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
