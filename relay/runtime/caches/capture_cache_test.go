package caches

import (
	"strconv"
	"strings"
	"testing"
)

func TestSnapshotRepeatIsDropped(t *testing.T) {
	snapshots := NewSnapshots()
	if !snapshots.Changed("stats:", "h-1") {
		t.Fatal("the first snapshot was dropped")
	}
	if snapshots.Changed("stats:", "h-1") {
		t.Fatal("a repeated snapshot hash was forwarded")
	}
	if !snapshots.Changed("stats:", "h-2") {
		t.Fatal("a changed snapshot was dropped")
	}
}

func TestSnapshotKeysAreSeparate(t *testing.T) {
	snapshots := NewSnapshots()
	snapshots.Changed("container:inventory", "h-1")
	if !snapshots.Changed("container:equipment", "h-1") {
		t.Fatal("one container's hash suppressed another container")
	}
}

func TestKeysPastTheCapacityAreForwardedAndNotHeld(t *testing.T) {
	snapshots := NewSnapshots()
	for i := range SnapshotKeyCapacity + 10 {
		key := "container:" + strconv.Itoa(i) + strings.Repeat("x", 4096)
		if !snapshots.Changed(key, strings.Repeat("h", 4096)) {
			t.Fatalf("a new key %d was dropped", i)
		}
	}
	if snapshots.Size() != SnapshotKeyCapacity {
		t.Fatalf("the cache holds %d keys past its capacity %d", snapshots.Size(), SnapshotKeyCapacity)
	}
	if snapshots.Changed("container:0"+strings.Repeat("x", 4096), strings.Repeat("h", 4096)) {
		t.Fatal("a held key's repeat was forwarded after the capacity was reached")
	}
	if !snapshots.Changed("container:0"+strings.Repeat("x", 4096), "h-2") {
		t.Fatal("a held key's change was dropped after the capacity was reached")
	}
	if snapshots.Size() != SnapshotKeyCapacity {
		t.Fatalf("a held key's change grew the cache to %d", snapshots.Size())
	}
}

func TestEventWithoutHashIsAlwaysForwarded(t *testing.T) {
	snapshots := NewSnapshots()
	for range 2 {
		if !snapshots.Changed("xp_gained:", "") {
			t.Fatal("an event without a hash was dropped")
		}
	}
}
