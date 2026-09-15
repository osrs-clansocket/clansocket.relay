package caches

import (
	"testing"
	"time"
)

func TestRepeatInsideWindowIsDropped(t *testing.T) {
	now := time.Now()
	d := NewDedup(time.Minute, now)

	if !d.Fresh("a", now) {
		t.Fatal("first sighting reported as duplicate")
	}
	if d.Fresh("a", now.Add(time.Second)) {
		t.Fatal("repeat inside the window was admitted")
	}
}

func TestRepeatOutsideWindowIsAdmitted(t *testing.T) {
	now := time.Now()
	d := NewDedup(time.Minute, now)

	d.Fresh("a", now)
	if !d.Fresh("a", now.Add(2*time.Minute)) {
		t.Fatal("repeat outside the window was dropped")
	}
}

// The plugin supplies dedupHash optionally. Treating absent as one repeated key
// would collapse every unhashed event in the window into a single survivor.
func TestEmptyHashIsAlwaysFresh(t *testing.T) {
	now := time.Now()
	d := NewDedup(time.Minute, now)

	for i := 0; i < 3; i++ {
		if !d.Fresh("", now) {
			t.Fatal("an unhashed event was dropped as a duplicate")
		}
	}
	if d.Size() != 0 {
		t.Fatalf("unhashed events occupied %d map slots", d.Size())
	}
}

func TestSweepBoundsGrowth(t *testing.T) {
	now := time.Now()
	d := NewDedup(time.Minute, now)

	d.Fresh("old", now)
	// Past the sweep deadline and past the window, so the entry is collectable.
	d.Fresh("new", now.Add(3*time.Minute))

	if d.Size() != 1 {
		t.Fatalf("size = %d, want 1 — the expired entry was not swept", d.Size())
	}
}
