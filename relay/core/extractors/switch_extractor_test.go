package extractors

import (
	"reflect"
	"strings"
	"testing"

	"relay/core/types"
)

const registered = `public static final SwitchRegistry LOOT = new SwitchRegistry("Loot",
        SocketConfig::streamLoot, "streamLoot", SpriteID.Icon._0, "loot");
public static final SwitchRegistry BANK = new SwitchRegistry("Bank", SocketConfig::streamBank, "streamBank", 1,
        "bank_open", "bank_close");
Set<SwitchRegistry> COMPACT = Set.of(SwitchRegistry.LOOT,
        SwitchRegistry.BANK);
Set<SwitchRegistry> HIDDEN = Set.of(SwitchRegistry.BANK);
`

func switchesOf(source string) ([]types.WireSwitch, error) {
	s := &scan{files: map[string]string{"Registry.java": source}}
	return s.switches()
}

func TestEachSwitchCarriesItsEventsAndItsPlaceInThePanel(t *testing.T) {
	found, err := switchesOf(registered)
	if err != nil {
		t.Fatal(err)
	}
	want := []types.WireSwitch{
		{Name: "Loot", Key: "streamLoot", Compact: true, Events: []string{"loot"}},
		{Name: "Bank", Key: "streamBank", Hidden: true, Compact: true, Events: []string{"bank_close", "bank_open"}},
	}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("read %+v, want %+v", found, want)
	}
}

func TestTheEventsSentAndTheEventsDeclaredAreOneSet(t *testing.T) {
	const unswitched = `Set<String> UNSWITCHED = Set.of(SocketConstants.EVENT_IDENTITY, "login_state");`
	sent := func(names ...string) map[string]map[string]bool {
		events := map[string]map[string]bool{}
		for _, name := range names {
			record(events, name, nil)
		}
		return events
	}
	for name, c := range map[string]struct {
		events map[string]map[string]bool
		want   string
	}{
		"the same set":        {sent("loot", "bank_open", "bank_close", "identity", "login_state"), ""},
		"an undeclared event": {sent("loot", "bank_open", "bank_close", "identity", "login_state", "stray"), "stray is sent and not declared"},
		"an unbuilt event":    {sent("loot", "bank_open", "identity", "login_state"), "bank_close is declared and never built"},
	} {
		s := &scan{
			files:     map[string]string{"Registry.java": registered + unswitched},
			constants: map[string]string{"EVENT_IDENTITY": "identity"}, events: c.events,
		}
		switches, err := s.switches()
		if err != nil {
			t.Fatal(err)
		}
		err = s.agrees(switches)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.HasSuffix(err.Error(), ": "+c.want)) {
			t.Errorf("%s was answered with %v, want %q", name, err, c.want)
		}
	}
}

func TestASourceWhoseSwitchesDoNotAgreeIsRefused(t *testing.T) {
	for name, source := range map[string]string{
		"no switch":          "class Registry {}",
		"an unread event":    strings.Replace(registered, "\"loot\"", "loot()", 1),
		"an unknown card":    strings.Replace(registered, "Set.of(SwitchRegistry.BANK)", "Set.of(SwitchRegistry.GONE)", 1),
		"a missing argument": `X = new SwitchRegistry("Loot", getter)`,
	} {
		if found, err := switchesOf(source); err == nil {
			t.Errorf("%s was read as %+v", name, found)
		}
	}
}
