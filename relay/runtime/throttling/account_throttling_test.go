package throttling

import "testing"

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

func TestAccountCapReleasesMapSlot(t *testing.T) {
	c := NewAccountCap(1)

	c.Acquire("h")
	c.Release("h")

	if len(c.open) != 0 {
		t.Fatalf("map retained %d entries after release", len(c.open))
	}
}

func TestAccountCapIsPerAccount(t *testing.T) {
	c := NewAccountCap(1)

	c.Acquire("a")
	if !c.Acquire("b") {
		t.Fatal("one account's cap blocked another account")
	}
}
