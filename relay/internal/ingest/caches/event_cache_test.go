package caches

import "testing"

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

func TestEventWithoutHashIsAlwaysForwarded(t *testing.T) {
	snapshots := NewSnapshots()
	if !snapshots.Changed("xp_gained:", "") || !snapshots.Changed("xp_gained:", "") {
		t.Fatal("an event without a hash was dropped")
	}
}
