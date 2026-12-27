package assets

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/generators"
	"relay/core/parsers"
	"relay/core/types"
)

const panelPage = "../../../wiki/Side-Panel.md"

func pluginWire(t *testing.T) types.Wire {
	t.Helper()
	wire, err := parsers.ParseWire(declarations.Wire())
	if err != nil || len(wire.Switches) == 0 {
		t.Fatalf("the plugin wire declaration gives %d switches (%v)", len(wire.Switches), err)
	}
	return wire
}

func sorted(values []string) []string {
	return slices.Sorted(slices.Values(values))
}

func TestTheRelayKnowsEachSwitchOfThePlugin(t *testing.T) {
	var keys []string
	for _, s := range pluginWire(t).Switches {
		keys = append(keys, s.Key)
	}
	if !slices.Equal(sorted(constants.StreamSwitches), sorted(keys)) {
		t.Errorf("the relay names %v and the plugin %v", constants.StreamSwitches, keys)
	}
}

func TestTheStreamListEqualsThePluginsSwitches(t *testing.T) {
	data, err := Files.ReadFile("switch.asset.json")
	if err != nil {
		t.Fatalf("the stream list is not embedded: %v", err)
	}
	var listed struct {
		Always  []struct{ Events []string }
		Streams []struct {
			Name, Key string
			Events    []string
		}
	}
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatalf("the stream list does not parse: %v", err)
	}
	wire := pluginWire(t)
	held := map[string]types.WireSwitch{}
	unswitched := map[string]bool{}
	for _, event := range wire.Events {
		unswitched[event.Type] = true
	}
	for _, s := range wire.Switches {
		held[s.Key] = s
		for _, event := range s.Events {
			delete(unswitched, event)
		}
	}
	for _, stream := range listed.Streams {
		s := held[stream.Key]
		if s.Name != stream.Name || !slices.Equal(s.Events, sorted(stream.Events)) {
			t.Errorf("the list reads %+v and the plugin %+v", stream, s)
		}
		delete(held, stream.Key)
	}
	for key := range held {
		t.Errorf("the list lacks the switch %q", key)
	}
	for _, kind := range listed.Always {
		for _, event := range kind.Events {
			if !unswitched[event] {
				t.Errorf("the list says %q is always sent, and the plugin sends no such event without a switch", event)
			}
			delete(unswitched, event)
		}
	}
	for event := range unswitched {
		t.Errorf("the list lacks the event %q, which no switch turns off", event)
	}
}

func TestTheWikiListsEachCardOfThePanel(t *testing.T) {
	page, err := os.ReadFile(panelPage)
	if err != nil {
		t.Fatalf("the wiki page of the panel is missing: %v", err)
	}
	cards := func(opening string) []string {
		_, rest, ok := strings.Cut(string(page), opening)
		if !ok {
			t.Fatalf("the page has no list that opens with %q", opening)
		}
		_, list, _ := strings.Cut(rest, ": ")
		list, _, _ = strings.Cut(list, ".\n")
		return sorted(strings.Split(strings.Replace(list, " and ", ", ", 1), ", "))
	}
	var frequent, occasional []string
	for _, s := range pluginWire(t).Switches {
		switch {
		case s.Hidden:
		case s.Compact:
			occasional = append(occasional, s.Name)
		default:
			frequent = append(frequent, s.Name)
		}
	}
	for opening, want := range map[string][]string{
		"Cards for frequent streams":   frequent,
		"Cards for occasional streams": occasional,
	} {
		if got := cards(opening); !slices.Equal(got, sorted(want)) {
			t.Errorf("%s: the page lists %v and the panel shows %v", opening, got, sorted(want))
		}
	}
}

func TestConsumerDirectoryHasItsShape(t *testing.T) {
	data, err := Files.ReadFile("consumer.asset.json")
	if err != nil {
		t.Fatalf("the consumer directory is not embedded: %v", err)
	}
	var directory struct {
		Schema    int `json:"schema"`
		Consumers []struct {
			Name    string `json:"name"`
			URL     string `json:"url"`
			Summary string `json:"summary"`
		} `json:"consumers"`
	}
	if err := json.Unmarshal(data, &directory); err != nil {
		t.Fatalf("the consumer directory does not parse: %v", err)
	}
	if directory.Schema != 1 || len(directory.Consumers) == 0 {
		t.Fatalf("the directory reads schema %d with %d consumers", directory.Schema, len(directory.Consumers))
	}
	for _, c := range directory.Consumers {
		if c.Name == "" || !strings.HasPrefix(c.URL, "https://") || c.Summary == "" {
			t.Errorf("consumer %+v lacks a name, an https URL or a summary", c)
		}
	}
	if directory.Consumers[0].URL != "https://osrsclans.cc" {
		t.Errorf("the first consumer is %q, want osrsclans.cc", directory.Consumers[0].URL)
	}
}

func TestTheGuideNamesEachRouteAServiceCalls(t *testing.T) {
	guide, err := Files.ReadFile("consumer.asset.html")
	if err != nil {
		t.Fatalf("the guide is not embedded: %v", err)
	}
	called := 0
	for _, endpoint := range generators.Endpoints() {
		if endpoint.Method != http.MethodPost {
			continue
		}
		called++
		if name := path.Base(endpoint.Path); !strings.Contains(string(guide), "/"+name) {
			t.Errorf("the guide does not name the route %q", endpoint.Path)
		}
	}
	if called == 0 {
		t.Error("the contract lists no route a service calls")
	}
}

func TestEachCountByNameHasItsTable(t *testing.T) {
	pages, err := fs.Glob(Files, "*.asset.html")
	if err != nil {
		t.Fatalf("the pages are not listed: %v", err)
	}
	var shown strings.Builder
	for _, page := range pages {
		text, err := Files.ReadFile(page)
		if err != nil {
			t.Fatalf("the page %q is not embedded: %v", page, err)
		}
		shown.Write(text)
	}
	tables := 0
	for group, figures := range map[string]reflect.Type{
		"totals": reflect.TypeFor[types.Totals](),
		"health": reflect.TypeFor[types.Health](),
	} {
		for field := range figures.NumField() {
			figure := figures.Field(field)
			if figure.Type.Kind() != reflect.Map {
				continue
			}
			tables++
			if name := group + "." + figure.Tag.Get("json"); !strings.Contains(shown.String(), `data-map="`+name+`"`) {
				t.Errorf("no page shows the counts of %q", name)
			}
		}
	}
	if tables == 0 {
		t.Error("the figures hold no count by name")
	}
}

func TestThePrivacyPagePromisesNoShorterTimeThanTheRelayKeeps(t *testing.T) {
	page, err := Files.ReadFile("privacy.asset.html")
	if err != nil {
		t.Fatalf("the privacy page is not embedded: %v", err)
	}
	text := strings.Join(strings.Fields(string(page)), " ")
	idle := constants.LimiterIdle + constants.PruneInterval
	for promise, held := range map[string]struct{ stated, kept time.Duration }{
		"dropped after 10 minutes without a request":   {10 * time.Minute, idle},
		"Dropped after 10 minutes without a prompt":    {10 * time.Minute, idle},
		"Dropped within 20 minutes of your last batch": {20 * time.Minute, constants.BatchWindow + constants.PruneInterval},
	} {
		if !strings.Contains(text, promise) {
			t.Errorf("the page no longer says %q", promise)
		}
		if held.kept > held.stated {
			t.Errorf("the page says %q, and the relay keeps the mark for %v", promise, held.kept)
		}
	}
}

func TestEveryPanelTheNavigationNamesIsEmbedded(t *testing.T) {
	index, err := Files.ReadFile(PageFile)
	if err != nil {
		t.Fatalf("the page is not embedded: %v", err)
	}
	const marker = `data-panel="`
	panels := 0
	for rest := string(index); strings.Contains(rest, marker); {
		_, after, _ := strings.Cut(rest, marker)
		name, tail, _ := strings.Cut(after, `"`)
		if _, err := Files.ReadFile(name + ".asset.html"); err != nil {
			t.Errorf("the panel %q has no asset file", name)
		}
		panels++
		rest = tail
	}
	if tabs := strings.Count(string(index), `data-tab="`); panels != tabs {
		t.Errorf("the navigation names %d panels for %d tabs", panels, tabs)
	}
}
