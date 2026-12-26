package constants

import (
	"os"
	"strings"
	"testing"
	"time"
)

const webServerTemplate = "../../../deploy/nginx/sites-available/clansocket.template"

func readTimeout(t *testing.T, site, location string) time.Duration {
	t.Helper()
	_, rest, found := strings.Cut(site, "    location "+location+" {\n")
	block, _, closed := strings.Cut(rest, "\n    }\n")
	if !found || !closed {
		t.Fatalf("the web server's template holds no location %q", location)
	}
	_, rest, found = strings.Cut(block, "proxy_read_timeout ")
	value, _, _ := strings.Cut(rest, ";")
	timeout, err := time.ParseDuration(value)
	if !found || err != nil {
		t.Fatalf("the location %q names no read timeout: %q (%v)", location, value, err)
	}
	return timeout
}

func TestTheWebServerOutwaitsEachAnswerOfTheRelay(t *testing.T) {
	text, err := os.ReadFile(webServerTemplate)
	if err != nil {
		t.Fatalf("the web server's template is missing: %v", err)
	}
	for location, longest := range map[string]time.Duration{
		"~ ^/v1/clans/[^/]+/data-requests$": ConsentWait + DataRequestSecondsMax*time.Second,
		"/":                                 max(ConsentWait, StatsKeepalive),
	} {
		if got := readTimeout(t, string(text), location); got <= longest {
			t.Errorf("the web server ends %q after %v, and the relay answers within %v", location, got, longest)
		}
	}
}
