package writers

import (
	"testing"

	"relay/core/declarations"
	"relay/core/generators"
	"relay/core/types"
	"relay/presentation/assets"
)

const regenerate = "run `go run ./runtime/protocol/entrypoints` and commit the result"

func sources(t *testing.T) (types.Wire, types.EventDocs) {
	t.Helper()
	wire, err := generators.ParseWire(declarations.Wire())
	if err != nil {
		t.Fatalf("the plugin wire declaration does not parse: %v", err)
	}
	docs, err := generators.ParseFields(declarations.Fields())
	if err != nil {
		t.Fatalf("the event field declaration does not parse: %v", err)
	}
	return wire, docs
}

func TestGeneratedContractIsNotStale(t *testing.T) {
	wire, docs := sources(t)
	if string(declarations.Contract()) != ProtocolMarkdown(wire, docs) {
		t.Fatalf("the protocol declaration is stale; %s", regenerate)
	}
}

func TestGeneratedReferenceIsNotStale(t *testing.T) {
	committed, err := assets.Files.ReadFile("protocol.generated.html")
	if err != nil {
		t.Fatalf("the generated API reference is missing (%v); %s", err, regenerate)
	}
	wire, docs := sources(t)
	if string(committed) != ProtocolHTML(wire, docs) {
		t.Fatalf("the generated API reference is stale; %s", regenerate)
	}
}

func TestGeneratedSpecIsNotStale(t *testing.T) {
	committed, err := assets.Files.ReadFile(assets.ProtocolFile)
	if err != nil {
		t.Fatalf("the generated JSON reference is missing (%v); %s", err, regenerate)
	}
	wire, docs := sources(t)
	if string(committed) != ProtocolJSON(wire, docs) {
		t.Fatalf("the generated JSON reference is stale; %s", regenerate)
	}
}
