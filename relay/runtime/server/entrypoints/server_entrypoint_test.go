package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
)

const (
	deployment        = "../../../../deploy"
	webServerTemplate = deployment + "/nginx/sites-available/clansocket.template"
	unitTemplates     = deployment + "/systemd/*.service.template"
)

func besideTheDeployment(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(deployment); errors.Is(err, fs.ErrNotExist) {
		t.Skip("the folder of the deployment does not stand beside this module")
	}
}

func values(block, name string) [][]string {
	var found [][]string
	for _, line := range strings.Split(block, "\n") {
		if rest, held := strings.CutPrefix(strings.TrimSpace(line), name+" "); held {
			found = append(found, strings.Fields(strings.TrimSuffix(rest, ";")))
		}
	}
	return found
}

func wholeAddresses(site string) []string {
	var found []string
	for _, host := range strings.Split(site, "\nserver {")[1:] {
		names := values(host, "server_name")[0]
		access, failures := values(host, "access_log"), values(host, "error_log")
		whole := len(access) == 0 || slices.ContainsFunc(access, func(log []string) bool {
			return len(log) < 2 || log[1] != "clansocket_short"
		})
		kept := len(failures) == 0 || slices.ContainsFunc(failures, func(log []string) bool {
			return log[0] != os.DevNull
		})
		hub := len(names) == 1 && strings.HasPrefix(names[0], "occs.")
		if whole || kept && !hub {
			found = append(found, names[0])
		}
	}
	return found
}

func trustedCallers(site string) []string {
	var found []string
	for _, location := range strings.Split(site, "\n    location ")[1:] {
		place, rest, _ := strings.Cut(location, " {\n")
		block, _, _ := strings.Cut(rest, "\n    }")
		relayed := slices.ContainsFunc(values(block, "proxy_pass"), func(target []string) bool {
			return target[0] == "http://clansocket_relay"
		})
		written := slices.ContainsFunc(values(block, "proxy_set_header"), func(header []string) bool {
			return slices.Equal(header, []string{"X-Forwarded-For", "$remote_addr"})
		})
		if relayed && !written {
			found = append(found, place)
		}
	}
	return found
}

func unheard(unit string) bool {
	families, limited := strings.CutPrefix(unit[max(0, strings.Index(unit, "RestrictAddressFamilies=")):], "RestrictAddressFamilies=")
	line, _, _ := strings.Cut(families, "\n")
	return strings.Contains(unit, "\nType=notify\n") && limited && !slices.Contains(strings.Fields(line), "AF_UNIX")
}

func TestTheWebServerKeepsNoWholeAddressAndWritesEachCallerNew(t *testing.T) {
	besideTheDeployment(t)
	text, err := os.ReadFile(webServerTemplate)
	if err != nil {
		t.Fatalf("the web server's template is missing: %v", err)
	}
	site := string(text)
	if hosts := strings.Count(site, "\nserver {"); hosts != 4 {
		t.Errorf("the template holds %d hosts", hosts)
	}
	if found := wholeAddresses(site); found != nil {
		t.Errorf("a whole address is kept by %q", found)
	}
	if found := trustedCallers(site); found != nil {
		t.Errorf("the caller's own address is passed on by %q", found)
	}
	short, silent := "    access_log /log clansocket_short;\n", "    error_log /dev/null crit;\n"
	planted := ""
	for _, host := range [][2]string{
		{"kept", short + "    error_log /log warn;\n"}, {"inherited", short}, {"unshortened", "    access_log /log;\n" + silent},
		{"silent", silent}, {"clean", short + silent}, {"occs.example", short + "    error_log /log warn;\n"},
	} {
		planted += "\nserver {\n    server_name " + host[0] + ";\n" + host[1] + "}"
	}
	if found := wholeAddresses(planted); !slices.Equal(found, []string{"kept", "inherited", "unshortened", "silent"}) {
		t.Errorf("the planted hosts answer %q", found)
	}
	for _, header := range []string{"", "        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n"} {
		location := "\n    location /planted {\n        proxy_pass http://clansocket_relay;\n" + header + "    }\n"
		if found := trustedCallers(location); !slices.Equal(found, []string{"/planted"}) {
			t.Errorf("a location with %q answers %q", header, found)
		}
	}
}

func TestEachUnitThatSendsANoticeMayOpenTheLocalSocket(t *testing.T) {
	besideTheDeployment(t)
	units, err := filepath.Glob(unitTemplates)
	if err != nil || len(units) != 3 {
		t.Fatalf("the unit templates are %q (%v)", units, err)
	}
	for _, unit := range units {
		text, err := os.ReadFile(unit)
		if err != nil || unheard(string(text)) {
			t.Errorf("%s sends a notice nobody hears (%v)", unit, err)
		}
	}
	for text, want := range map[string]bool{
		"[Service]\nType=notify\nRestrictAddressFamilies=AF_INET AF_INET6\n": true,
		"[Service]\nType=notify\nRestrictAddressFamilies=AF_INET AF_UNIX\n":  false,
		"[Service]\nType=simple\nRestrictAddressFamilies=AF_INET\n":          false,
		"[Service]\nType=notify\n":                                           false,
	} {
		if got := unheard(text); got != want {
			t.Errorf("%q answers %v", text, got)
		}
	}
}

func locationOf(site, address string) string {
	for _, rest := range strings.Split(site, "\n    location ~ ")[1:] {
		pattern, _, _ := strings.Cut(rest, " {\n")
		if regexp.MustCompile(pattern).MatchString(address) {
			return "~ " + pattern
		}
	}
	return "/"
}

func readTimeout(t *testing.T, site, address string) time.Duration {
	t.Helper()
	location := locationOf(site, address)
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
	besideTheDeployment(t)
	text, err := os.ReadFile(webServerTemplate)
	if err != nil {
		t.Fatalf("the web server's template is missing: %v", err)
	}
	window := constants.ConsentWait + constants.DataRequestSecondsMax*time.Second
	for address, longest := range map[string]time.Duration{
		"/v1/clans/iron%20foundry/data-requests":  window,
		"/v1/players/4519273648123/data-requests": window,
		"/v1/clans/iron%20foundry/claim":          constants.ConsentWait,
		"/v1/players/claim":                       constants.ConsentWait,
		"/v1/verify":                              constants.ConsentWait,
		"/v1/stats/stream":                        constants.StatsKeepalive,
	} {
		if got := readTimeout(t, string(text), address); got <= longest {
			t.Errorf("the web server ends %q after %v, and the relay answers within %v", address, got, longest)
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
