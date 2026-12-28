package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
)

const webServerTemplate = "../../../../deploy/nginx/sites-available/clansocket.template"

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

func TestAReleaseNamesItsVersionAndADevelopmentStartNamesNone(t *testing.T) {
	if got := released(true); got != "dev" {
		t.Errorf("a development start names %q", got)
	}
	numbers := strings.Split(released(false), ".")
	if len(numbers) != 3 {
		t.Fatalf("a release names %q", released(false))
	}
	for _, number := range numbers {
		if _, err := strconv.ParseUint(number, 10, 32); err != nil {
			t.Errorf("a release names %q: %v", released(false), err)
		}
	}
}

func TestTheWebServerOutwaitsEachAnswerOfTheRelay(t *testing.T) {
	text, err := os.ReadFile(webServerTemplate)
	if err != nil {
		t.Fatalf("the web server's template is missing: %v", err)
	}
	for location, longest := range map[string]time.Duration{
		"~ ^/v1/clans/[^/]+/data-requests$": constants.ConsentWait + constants.DataRequestSecondsMax*time.Second,
		"/":                                 max(constants.ConsentWait, constants.StatsKeepalive),
	} {
		if got := readTimeout(t, string(text), location); got <= longest {
			t.Errorf("the web server ends %q after %v, and the relay answers within %v", location, got, longest)
		}
	}
}

func TestADevelopmentStartListensOnTheLoopbackAddressAlone(t *testing.T) {
	t.Setenv("CLANSOCKET_ADDR", "")
	t.Setenv("CLANSOCKET_SIGNING_SEED", "")
	for _, planted := range []struct {
		words   []string
		address string
	}{
		{nil, "127.0.0.1:18787"},
		{[]string{"1024"}, "127.0.0.1:1024"},
		{[]string{"18799"}, "127.0.0.1:18799"},
		{[]string{"65535"}, "127.0.0.1:65535"},
		{[]string{""}, ""},
		{[]string{"0"}, ""},
		{[]string{"1023"}, ""},
		{[]string{"65536"}, ""},
		{[]string{"-18799"}, ""},
		{[]string{"abc"}, ""},
		{[]string{"0.0.0.0:18799"}, ""},
		{[]string{"18799", "18800"}, ""},
	} {
		address, seed, err := bootValues(true, append([]string{"-dev"}, planted.words...))
		if address != planted.address {
			t.Errorf("%q listens on %q, want %q", planted.words, address, planted.address)
		}
		if refused := planted.address == ""; refused != (err != nil) || refused != (seed == "") {
			t.Errorf("%q answers the error %v", planted.words, err)
		}
	}
}

func TestADevelopmentStartRefusesTheValuesOfADeployment(t *testing.T) {
	for _, name := range []string{"CLANSOCKET_ADDR", "CLANSOCKET_SIGNING_SEED"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CLANSOCKET_ADDR", "")
			t.Setenv("CLANSOCKET_SIGNING_SEED", "")
			t.Setenv(name, "planted")
			if address, _, err := bootValues(true, []string{"-dev"}); err == nil {
				t.Errorf("the start listens on %q", address)
			}
		})
	}
}
