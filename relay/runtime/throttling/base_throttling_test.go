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

func TestAWholeBatchPassesOnceAndTheRefillPaysForItFirst(t *testing.T) {
	now := time.Now()
	b := NewBucket(10, 2, now)

	if !b.AllowWhole(14, now) {
		t.Fatal("a bucket with tokens refused a whole batch")
	}
	if b.Allow(now.Add(2 * time.Second)) {
		t.Fatal("a frame passed before the refill had paid the 4 tokens owed and one more")
	}
	if !b.Allow(now.Add(2500 * time.Millisecond)) {
		t.Fatal("a frame was refused after the refill had paid the debt and one token")
	}
}

func TestARaisedCapacityIsGrantedAtOnceAndALoweredOneCutsTheTokens(t *testing.T) {
	now := time.Now()
	b := NewBucket(30, 1, now)
	b.AllowWhole(30, now)

	b.Reconfigure(500, 1, now)
	for i := 0; i < 470; i++ {
		if !b.Allow(now) {
			t.Fatalf("the raised bucket held %d tokens, want the 470 added", i)
		}
	}
	if b.Allow(now) {
		t.Fatal("the raised bucket granted more than the added capacity")
	}

	b = NewBucket(5, 1, now)
	b.Reconfigure(1, 1, now)
	if !b.Allow(now) || b.Allow(now) {
		t.Fatal("a lowered bucket held another count than its new capacity")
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
