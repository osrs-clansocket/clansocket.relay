package throttling

import (
	"testing"
	"time"
)

func TestBucketDrainsAndRefills(t *testing.T) {
	now := time.Now()
	b := NewBucket(2, 1, now)

	for i := 0; i < 2; i++ {
		if !b.Allow(now) {
			t.Fatalf("a full bucket refused token %d of its own capacity", i+1)
		}
	}
	if b.Allow(now) {
		t.Fatal("an empty bucket allowed a batch")
	}
	if !b.Allow(now.Add(time.Second)) {
		t.Fatal("the bucket did not refill")
	}
}

func TestBucketStartsFull(t *testing.T) {
	now := time.Now()
	if !NewBucket(1, 1, now).Allow(now) {
		t.Fatal("a freshly connected client was throttled immediately")
	}
}

// A clock moving backwards must not drain the bucket, or a time adjustment
// locks clients out.
func TestBackwardsClockDoesNotDrain(t *testing.T) {
	now := time.Now()
	b := NewBucket(2, 1, now)

	b.Allow(now)
	if !b.Allow(now.Add(-time.Hour)) {
		t.Fatal("a backwards clock refused a batch")
	}
}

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

// An account that connects once and leaves must not hold a map slot forever.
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
