package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"relay/core/converters"
)

func fromRelay(path string) string {
	return filepath.Join("..", "..", "..", path)
}

func TestTheDerivedBrandAssetsAreCurrent(t *testing.T) {
	for _, a := range assets {
		moved := asset{source: fromRelay(a.source), target: a.target, derive: a.derive}
		want, err := derived(moved)
		if err != nil {
			t.Fatalf("%s does not derive: %v", a.source, err)
		}
		committed, err := os.ReadFile(fromRelay(a.target))
		if err != nil {
			t.Fatalf("%s is missing; run `go run ./runtime/icon/entrypoints`: %v", a.target, err)
		}
		if !bytes.Equal(committed, want) {
			t.Fatalf("%s is stale; run `go run ./runtime/icon/entrypoints`", a.target)
		}
	}
}

func TestTheIconKeepsOnlySmallImages(t *testing.T) {
	ico, err := os.ReadFile(fromRelay(iconPath))
	if err != nil {
		t.Fatalf("the icon is missing: %v", err)
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count == 0 {
		t.Fatal("the icon holds no image")
	}
	for i := range count {
		if s := converters.IconSide(ico[converters.IconHeader+i*converters.IconEntry]); s > converters.IconMaxSide {
			t.Fatalf("the icon keeps a %d pixel image", s)
		}
	}
}
