package state

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAResentBatchOfTheSameRunIsHeldOnce(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()

	if !batches.Fresh("acct", "run-a", 1, now) || !batches.Fresh("acct", "run-a", 2, now) {
		t.Fatal("a batch of a new origin was refused")
	}
	if batches.Fresh("acct", "run-a", 2, now) || batches.Fresh("acct", "run-a", 1, now) {
		t.Fatal("a batch at or below the highest origin passed again")
	}
	if !batches.Fresh("acct", "run-b", 1, now) {
		t.Fatal("the first batch of a new run was refused")
	}
	if !batches.Fresh("other", "run-a", 1, now) {
		t.Fatal("one account's origin refused another account's batch")
	}
}

func TestABatchResentOnManySocketsAtOnceIsFreshOnce(t *testing.T) {
	const sockets, origins = 8, 100
	batches := NewBatches(time.Minute)
	now := time.Now()
	for origin := int64(1); origin <= origins; origin++ {
		var fresh atomic.Int64
		var group sync.WaitGroup
		for range sockets {
			group.Go(func() {
				if batches.Fresh("acct", "run-a", origin, now) {
					fresh.Add(1)
				}
			})
		}
		group.Wait()
		if fresh.Load() != 1 {
			t.Fatalf("origin %d passed %d times, want 1", origin, fresh.Load())
		}
	}
}

func TestABatchWithoutAnOriginOrAccountAlwaysPasses(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()

	for range 2 {
		if !batches.Fresh("", "run-a", 1, now) || !batches.Fresh("acct", "", 1, now) || !batches.Fresh("acct", "run-a", 0, now) {
			t.Fatal("a batch with no account, run or origin was refused")
		}
	}
	if batches.Count() != 0 {
		t.Fatal("a batch with no origin left a mark")
	}
}

func TestAReleasedBatchIsFreshAgainAndAnOlderOneStaysHeld(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Fresh("acct", "run-a", 3, now)
	batches.Fresh("acct", "run-a", 4, now)

	batches.Release("acct", "run-a", 4)
	if !batches.Fresh("acct", "run-a", 4, now) {
		t.Fatal("a released batch was refused on its resend")
	}
	if batches.Fresh("acct", "run-a", 3, now) {
		t.Fatal("a release let an older origin pass")
	}
}

func TestAReleaseOfAnotherMarkLeavesTheMark(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Fresh("acct", "run-a", 5, now)

	batches.Release("acct", "run-a", 4)
	batches.Release("acct", "run-b", 5)
	batches.Release("other", "run-a", 5)
	if batches.Fresh("acct", "run-a", 5, now) {
		t.Fatal("a release that named another origin, run or account moved the mark")
	}
}

func TestAMarkAgesOutAfterItsWindow(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Fresh("acct", "run-a", 5, now)

	later := now.Add(3 * time.Minute)
	if !batches.Fresh("acct", "run-a", 5, later) {
		t.Fatal("a mark outlived its window")
	}
}
