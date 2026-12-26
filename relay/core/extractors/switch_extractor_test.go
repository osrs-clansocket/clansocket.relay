package extractors

import (
	"reflect"
	"strings"
	"testing"

	"relay/core/types"
)

const registered = `public static final SwitchRegistry LOOT = new SwitchRegistry("Loot",
        SocketConfig::streamLoot, "streamLoot", SpriteID.Icon._0);
public static final SwitchRegistry BANK = new SwitchRegistry("Bank", SocketConfig::streamBank, "streamBank", 1);
Map.entry("loot", SwitchRegistry.LOOT), Map.entry("bank_open", SwitchRegistry.BANK),
Map.entry("bank_close", SwitchRegistry.BANK), Map.entry("other", Other.LOOT));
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

func TestASourceWhoseSwitchesDoNotAgreeIsRefused(t *testing.T) {
	for name, source := range map[string]string{
		"no switch":          "class Registry {}",
		"an unknown event":   strings.Replace(registered, "SwitchRegistry.LOOT)", "SwitchRegistry.GONE)", 1),
		"an unknown card":    strings.Replace(registered, "Set.of(SwitchRegistry.BANK)", "Set.of(SwitchRegistry.GONE)", 1),
		"a missing argument": `X = new SwitchRegistry("Loot", getter)`,
	} {
		if found, err := switchesOf(source); err == nil {
			t.Errorf("%s was read as %+v", name, found)
		}
	}
}
