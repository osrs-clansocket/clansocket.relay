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

func TestBackwardsClockDoesNotDrain(t *testing.T) {
	now := time.Now()
	b := NewBucket(2, 1, now)

	b.Allow(now)
	if !b.Allow(now.Add(-time.Hour)) {
		t.Fatal("a backwards clock refused a batch")
	}
}
