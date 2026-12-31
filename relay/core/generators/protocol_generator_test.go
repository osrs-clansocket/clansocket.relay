package generators

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/parsers"
	"relay/core/types"
)

func testWire(t *testing.T) types.Wire {
	t.Helper()
	wire, err := parsers.ParseWire(declarations.Wire())
	if err != nil {
		t.Fatalf("the plugin wire declaration does not parse (%v); run `go run ./runtime/wire/entrypoints`", err)
	}
	return wire
}

func testDocs(t *testing.T) types.EventDocs {
	t.Helper()
	docs, err := parsers.ParseFields(declarations.Fields())
	if err != nil {
		t.Fatalf("the event field declaration does not parse (%v)", err)
	}
	return docs
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		set[v] = true
	}
	return set
}

func untold(fields map[string]types.FieldDoc) []string {
	var names []string
	for name, f := range fields {
		if f.Meaning == "" {
			names = append(names, name)
		}
	}
	return names
}

func TestAnEventFieldIsToldOrDeclaredSelfEvident(t *testing.T) {
	planted := map[string]types.FieldDoc{
		"told": {Type: "integer", Meaning: "a condition"}, "evident": {Type: "integer", Meaning: types.SelfEvident}, "missed": {Type: "integer"},
	}
	if got := untold(planted); len(got) != 1 || got[0] != "missed" {
		t.Fatalf("the reading found %v in the plant", got)
	}
	if got := untold(testDocs(t).Common); len(got) != 0 {
		t.Errorf("the common fields %v have no meaning", got)
	}
	docs := types.EventDocs{Events: map[string]types.EventDoc{"event": {Fields: planted}}}
	for name, want := range map[string]string{"told": "a condition", "evident": ""} {
		if f, ok := docs.Field("event", name); !ok || f.Meaning != want {
			t.Errorf("field %q publishes %q, want %q", name, f.Meaning, want)
		}
	}
}

func TestEveryPluginEventIsDocumented(t *testing.T) {
	wire, docs := testWire(t), testDocs(t)
	inWire := make(map[string]bool, len(wire.Events))
	for _, m := range wire.Events {
		inWire[m.Type] = true
		doc, ok := docs.Events[m.Type]
		if !ok {
			t.Errorf("event %q has no entry in the field declaration", m.Type)
			continue
		}
		if doc.Summary == "" || len(doc.Example) == 0 {
			t.Errorf("event %q needs a summary and an example", m.Type)
		}
		fields := setOf(m.Fields)
		for _, name := range m.Fields {
			if f, ok := docs.Field(m.Type, name); !ok || f.Type == "" {
				t.Errorf("field %q of event %q has no type", name, m.Type)
			}
		}
		for _, name := range untold(doc.Fields) {
			t.Errorf("field %q of event %q has no meaning; write what its name leaves open, or %q", name, m.Type, types.SelfEvident)
		}
		for name := range doc.Fields {
			if !fields[name] {
				t.Errorf("the field declaration documents field %q, which event %q does not send", name, m.Type)
			}
		}
		var example map[string]json.RawMessage
		if json.Unmarshal(doc.Example, &example) != nil {
			t.Errorf("the example of event %q is not a JSON object", m.Type)
			continue
		}
		for name := range example {
			if name != "type" && !fields[name] {
				t.Errorf("the example of event %q carries field %q, which the event does not send", m.Type, name)
			}
		}
	}
	for event := range docs.Events {
		if !inWire[event] {
			t.Errorf("the field declaration documents event %q, which the plugin does not send", event)
		}
	}
}

func TestEveryEventNamesItsSwitchOrIsAlwaysSent(t *testing.T) {
	wire, docs := testWire(t), testDocs(t)
	if len(wire.Switches) == 0 {
		t.Fatal("the plugin wire declaration names no switch")
	}
	named := make(map[string]string)
	for _, s := range wire.Switches {
		for _, event := range s.Events {
			named[event] = "Sent with the " + s.Name + " switch"
		}
	}
	for _, m := range wire.Events {
		want, gated := named[m.Type]
		if !gated {
			want = "Always sent"
		}
		if !strings.Contains(docs.Events[m.Type].Summary, want) {
			t.Errorf("the summary of event %q does not hold %q", m.Type, want)
		}
	}
}

func undecided(of reflect.Type) []string {
	var names []string
	for i := 0; i < of.NumField(); i++ {
		f := of.Field(i)
		if f.Tag.Get("desc") == "" {
			names = append(names, of.Name()+"."+f.Name)
		}
		if f.Type.Kind() == reflect.Struct {
			names = append(names, undecided(f.Type)...)
		}
	}
	return names
}

func TestEveryStatsFieldIsDescribedOrDeclaredSelfEvident(t *testing.T) {
	type planted struct {
		Told    int `desc:"a condition"`
		Evident int `desc:"-"`
		Missed  int
	}
	if got := undecided(reflect.TypeOf(planted{})); len(got) != 1 || got[0] != "planted.Missed" {
		t.Fatalf("the reading found %v in the plant", got)
	}
	for _, name := range undecided(reflect.TypeOf(types.Stats{})) {
		t.Errorf("stats field %s has no desc tag; write what its name leaves open, or %q", name, types.SelfEvident)
	}
}

func TestASelfEvidentFieldPublishesNoMeaning(t *testing.T) {
	type planted struct {
		Told    int `json:"told" desc:"a condition"`
		Evident int `json:"evident" desc:"-"`
	}
	fields := StatsFields(reflect.TypeOf(planted{}), "")
	if len(fields) != 2 || fields[0].Note != "a condition" || fields[1].Note != "" {
		t.Fatalf("the fields read %+v", fields)
	}
}

func TestProtocolVersionMatchesThePlugin(t *testing.T) {
	if wire := testWire(t); wire.ProtocolVersion != constants.ProtocolVersion {
		t.Fatalf("the relay speaks protocol %d and the plugin speaks %d", constants.ProtocolVersion, wire.ProtocolVersion)
	}
}

func TestEveryRelayFrameIsOneThePluginReads(t *testing.T) {
	wire := testWire(t)
	receives := setOf(wire.Receives)
	fields := setOf(wire.FieldNames)
	for _, f := range PluginFrames() {
		if f.Type != constants.TypeError && !receives[f.Type] {
			t.Errorf("the relay writes %q, which the plugin does not read", f.Type)
		}
		for _, name := range FrameFieldNames(f) {
			if !fields[name] {
				t.Errorf("the relay writes field %q on %q, which the plugin does not know", name, f.Type)
			}
		}
	}
}

func TestEveryFrameThePluginReadsHasAFactory(t *testing.T) {
	built := make(map[string]bool)
	for _, f := range PluginFrames() {
		built[f.Type] = true
	}
	for _, frameType := range testWire(t).Receives {
		if !built[frameType] {
			t.Errorf("the plugin reads %q and the relay has no factory for it", frameType)
		}
	}
}

func TestEveryConsumerCommandIsAPluginFrame(t *testing.T) {
	wire := testWire(t)
	receives := setOf(wire.Receives)
	fields := setOf(wire.FieldNames)
	for commandType, shape := range constants.ConsumerCommands {
		if !receives[commandType] {
			t.Errorf("consumer command %q is not a frame the plugin reads", commandType)
		}
		for _, name := range shape.Fields {
			if !fields[name] {
				t.Errorf("consumer command %q carries field %q, which the plugin does not know", commandType, name)
			}
		}
	}
}
