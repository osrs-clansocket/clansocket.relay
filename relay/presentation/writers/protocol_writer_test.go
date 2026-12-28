package writers

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"relay/core/declarations"
	"relay/core/parsers"
	"relay/core/types"
	"relay/presentation/assets"
)

const regenerate = "run `go run ./runtime/protocol/entrypoints` and commit the result"

func sources(t *testing.T) (types.Wire, types.EventDocs) {
	t.Helper()
	wire, err := parsers.ParseWire(declarations.Wire())
	if err != nil {
		t.Fatalf("the plugin wire declaration does not parse: %v", err)
	}
	docs, err := parsers.ParseFields(declarations.Fields())
	if err != nil {
		t.Fatalf("the event field declaration does not parse: %v", err)
	}
	return wire, docs
}

func vocabulary(t *testing.T) types.Vocabulary {
	t.Helper()
	words, err := parsers.ParseVocabulary(declarations.Vocabulary())
	if err != nil {
		t.Fatalf("the vocabulary declaration does not parse: %v", err)
	}
	return words
}

func TestGeneratedContractIsNotStale(t *testing.T) {
	wire, docs := sources(t)
	sum := sha256.Sum256([]byte(ProtocolMarkdown(wire, docs)))
	if declarations.Hash() != hex.EncodeToString(sum[:]) {
		t.Fatalf("the protocol declaration is stale; %s", regenerate)
	}
}

func TestTheThreeTextsAreTheSameOnEachRun(t *testing.T) {
	const runs = 20
	wire, docs := sources(t)
	words := vocabulary(t)
	texts := func() [3]string {
		return [3]string{ProtocolMarkdown(wire, docs), ProtocolHTML(wire, docs), ProtocolJSON(wire, docs, words)}
	}
	first := texts()
	for run := range runs {
		if texts() != first {
			t.Fatalf("run %d wrote another text from the same declarations", run)
		}
	}
}

func TestEachTableRowHasTheCellsOfItsHeader(t *testing.T) {
	wire, docs := sources(t)
	columns, rows := 0, 0
	for _, line := range strings.Split(ProtocolMarkdown(wire, docs), "\n") {
		if !strings.HasPrefix(line, "| ") {
			columns = 0
			continue
		}
		marks := strings.Count(line, "|") - strings.Count(line, `\|`)
		if columns == 0 {
			columns = marks
		}
		if marks != columns {
			t.Errorf("a row has %d marks and its header %d: %s", marks, columns, line)
		}
		rows++
	}
	if rows == 0 {
		t.Fatal("the reference holds no table row")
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
	if string(committed) != ProtocolJSON(wire, docs, vocabulary(t)) {
		t.Fatalf("the generated JSON reference is stale; %s", regenerate)
	}
}
