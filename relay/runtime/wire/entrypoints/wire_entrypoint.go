package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"

	"relay/core/converters"
	"relay/core/extractors"
	"relay/runtime/readers"
)

const (
	wirePath      = "core/declarations/wire.declaration.json"
	defaultSource = "dir:../plugin"
)

func main() {
	source := flag.String("source", defaultSource, "github:<owner>/<repo>@<ref> or dir:<path to a plugin checkout>")
	check := flag.Bool("check", false, "compare the source against the committed contract and fail on drift")
	flag.Parse()

	files, err := readers.LoadSource(*source)
	if err != nil {
		fail(err)
	}
	wire, err := extractors.Extract(files)
	if err != nil {
		fail(err)
	}
	wire.Source = *source
	rendered, err := converters.EncodeWire(wire)
	if err != nil {
		fail(err)
	}

	if *check {
		committed, err := os.ReadFile(wirePath)
		if err != nil {
			fail(fmt.Errorf("the committed plugin wire contract is missing: %w", err))
		}
		if !bytes.Equal(converters.WireWithoutSource(committed), converters.WireWithoutSource(rendered)) {
			fail(errors.New("the plugin wire surface drifted from the committed contract; run `go run ./runtime/wire/entrypoints` and adapt the relay"))
		}
		fmt.Println("plugin wire contract matches", *source)
		return
	}

	if err := os.WriteFile(wirePath, rendered, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("wrote", wirePath)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "wire:", err)
	os.Exit(1)
}
