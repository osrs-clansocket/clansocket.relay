package main

import (
	"fmt"
	"os"
	"path/filepath"

	"relay/core/declarations"
	"relay/core/parsers"
	"relay/presentation/writers"
)

const (
	contractPath = "core/declarations/protocol.generated.md"
	htmlPath     = "presentation/assets/protocol.generated.html"
	jsonPath     = "presentation/assets/protocol.generated.json"
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func write(path, text string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		fail(err)
	}
	fmt.Println("wrote", path)
}

func main() {
	out := contractPath
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	wire, err := parsers.ParseWire(declarations.Wire())
	if err != nil {
		fail(err)
	}
	docs, err := parsers.ParseFields(declarations.Fields())
	if err != nil {
		fail(err)
	}
	words, err := parsers.ParseVocabulary(declarations.Vocabulary())
	if err != nil {
		fail(err)
	}
	write(out, writers.ProtocolMarkdown(wire, docs))
	write(htmlPath, writers.ProtocolHTML(wire, docs))
	write(jsonPath, writers.ProtocolJSON(wire, docs, words))
}
