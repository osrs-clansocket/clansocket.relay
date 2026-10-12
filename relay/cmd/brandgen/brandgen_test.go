package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func fromApp(path string) string {
	return filepath.Join("..", "..", path)
}

func TestTheDerivedBrandAssetsAreCurrent(t *testing.T) {
	for _, a := range assets {
		moved := asset{source: fromApp(a.source), target: a.target, derive: a.derive}
		want, err := derived(moved)
		if err != nil {
			t.Fatalf("%s does not derive: %v", a.source, err)
		}
		committed, err := os.ReadFile(fromApp(a.target))
		if err != nil {
			t.Fatalf("%s is missing; run `npm run brand`: %v", a.target, err)
		}
		if !bytes.Equal(committed, want) {
			t.Fatalf("%s is stale; run `npm run brand`", a.target)
		}
	}
}

func TestTheIconKeepsOnlySmallImages(t *testing.T) {
	ico, err := os.ReadFile(fromApp(iconPath))
	if err != nil {
		t.Fatalf("the icon is missing: %v", err)
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count == 0 {
		t.Fatal("the icon holds no image")
	}
	for i := range count {
		if s := side(ico[iconHeader+i*iconEntry]); s > iconMaxSide {
			t.Fatalf("the icon keeps a %d pixel image", s)
		}
	}
}

func TestANonIconIsRefused(t *testing.T) {
	if _, err := smallIcon([]byte("not an icon")); err == nil {
		t.Fatal("a non-icon file was accepted")
	}
}
