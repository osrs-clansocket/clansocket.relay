package throttling

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestAccountCapBoundsConcurrentSockets(t *testing.T) {
	c := NewAccountCap(2)

	for i := 0; i < 2; i++ {
		if !c.Acquire("h") {
			t.Fatalf("the cap refused socket %d, within its limit", i+1)
		}
	}
	if c.Acquire("h") {
		t.Fatal("the cap allowed a third socket")
	}

	c.Release("h")
	if !c.Acquire("h") {
		t.Fatal("a released slot was not reusable")
	}
}

func TestAccountCapHoldsWhileManySocketsOpenAndClose(t *testing.T) {
	const limit, workers, rounds = 3, 16, 200
	c := NewAccountCap(limit)
	var held, past atomic.Int64
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			for range rounds {
				if !c.Acquire("h") {
					continue
				}
				if held.Add(1) > limit {
					past.Add(1)
				}
				held.Add(-1)
				c.Release("h")
			}
		})
	}
	group.Wait()

	if past.Load() != 0 {
		t.Fatalf("the cap of %d was passed %d times", limit, past.Load())
	}
	if len(c.open) != 0 {
		t.Fatalf("map retained %d entries after every socket closed", len(c.open))
	}
}

func TestAccountCapReleasesMapSlot(t *testing.T) {
	c := NewAccountCap(1)

	c.Acquire("h")
	c.Release("h")

	if len(c.open) != 0 {
		t.Fatalf("map retained %d entries after release", len(c.open))
	}
}

func TestAHeldPlaceIsFreedOnceHoweverOftenItsReleaseRuns(t *testing.T) {
	c := NewAccountCap(2)

	release, ok := c.Held("h")
	if !ok {
		t.Fatal("the first place was refused")
	}
	if _, ok := c.Held("h"); !ok {
		t.Fatal("the second place was refused")
	}
	release()
	release()
	if c.open["h"] != 1 {
		t.Fatalf("two releases of one place left %d held, want 1", c.open["h"])
	}
	if _, ok := c.Held("h"); !ok {
		t.Fatal("the freed place was refused")
	}
	if _, ok := c.Held("h"); ok {
		t.Fatal("a place past the count was given")
	}
}

func TestAccountCapIsPerAccount(t *testing.T) {
	c := NewAccountCap(1)

	c.Acquire("a")
	if !c.Acquire("b") {
		t.Fatal("one account's cap blocked another account")
	}
}
