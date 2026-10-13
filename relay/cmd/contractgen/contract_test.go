package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	deliverytypes "clansocket-go-app/internal/delivery/types"
	"clansocket-go-app/internal/ingest/constants"
)

func testWire(t *testing.T) pluginWire {
	t.Helper()
	wire, err := readPluginWire(filepath.Join("..", "..", pluginWirePath))
	if err != nil {
		t.Fatalf("the plugin wire contract is unreadable (%v); run `go run ./cmd/pluginwire`", err)
	}
	return wire
}

func testDocs(t *testing.T) eventDocs {
	t.Helper()
	docs, err := readEventDocs(filepath.Join("..", "..", eventDocsPath))
	if err != nil {
		t.Fatalf("the event reference is unreadable (%v)", err)
	}
	return docs
}

func TestEveryPluginEventIsDocumented(t *testing.T) {
	wire, docs := testWire(t), testDocs(t)
	inWire := make(map[string]bool, len(wire.Events))
	for _, m := range wire.Events {
		inWire[m.Type] = true
		doc, ok := docs.Events[m.Type]
		if !ok {
			t.Errorf("event %q has no entry in %s", m.Type, eventDocsPath)
			continue
		}
		if doc.Summary == "" || len(doc.Example) == 0 {
			t.Errorf("event %q needs a summary and an example", m.Type)
		}
		fields := setOf(m.Fields)
		for _, name := range m.Fields {
			if f, ok := docs.field(m.Type, name); !ok || f.Type == "" || f.Meaning == "" {
				t.Errorf("field %q of event %q has no type and meaning", name, m.Type)
			}
		}
		for name := range doc.Fields {
			if !fields[name] {
				t.Errorf("%s documents field %q, which event %q does not send", eventDocsPath, name, m.Type)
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
			t.Errorf("%s documents event %q, which the plugin does not send", eventDocsPath, event)
		}
	}
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		set[v] = true
	}
	return set
}

func TestGeneratedContractIsNotStale(t *testing.T) {
	committed, err := os.ReadFile(filepath.Join("..", "..", relativePath))
	if err != nil {
		t.Fatalf("the generated contract is missing (%v); run `go run ./cmd/contractgen`", err)
	}
	if string(committed) != render(testWire(t), testDocs(t)) {
		t.Fatalf("the generated contract is stale; run `go run ./cmd/contractgen` and commit %s", relativePath)
	}
}

func TestGeneratedReferenceIsNotStale(t *testing.T) {
	committed, err := os.ReadFile(filepath.Join("..", "..", htmlPath))
	if err != nil {
		t.Fatalf("the generated API reference is missing (%v); run `go run ./cmd/contractgen`", err)
	}
	if string(committed) != renderHTML(testWire(t), testDocs(t)) {
		t.Fatalf("the generated API reference is stale; run `go run ./cmd/contractgen` and commit %s", htmlPath)
	}
}

func TestGeneratedSpecIsNotStale(t *testing.T) {
	committed, err := os.ReadFile(filepath.Join("..", "..", jsonPath))
	if err != nil {
		t.Fatalf("the generated JSON reference is missing (%v); run `go run ./cmd/contractgen`", err)
	}
	if string(committed) != renderJSON(testWire(t), testDocs(t)) {
		t.Fatalf("the generated JSON reference is stale; run `go run ./cmd/contractgen` and commit %s", jsonPath)
	}
}

func TestEveryStatsFieldIsDescribed(t *testing.T) {
	for _, f := range statsFields(reflect.TypeOf(deliverytypes.Stats{}), "") {
		if f.Note == "" {
			t.Errorf("stats field %q has no desc tag", f.JSON)
		}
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
	for _, f := range pluginFrames() {
		if f.Type != constants.TypeError && !receives[f.Type] {
			t.Errorf("the relay writes %q, which the plugin does not read", f.Type)
		}
		for _, name := range frameFieldNames(f) {
			if !fields[name] {
				t.Errorf("the relay writes field %q on %q, which the plugin does not know", name, f.Type)
			}
		}
	}
}

func TestEveryFrameThePluginReadsHasAFactory(t *testing.T) {
	built := make(map[string]bool)
	for _, f := range pluginFrames() {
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
