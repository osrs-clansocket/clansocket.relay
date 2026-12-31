package state

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func accepting() bool { return true }

func refusing() bool { return false }

func TestAResentBatchOfTheSameRunIsHeldOnce(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()

	if !batches.Judge("acct", "run-a", 1, now, accepting) || !batches.Judge("acct", "run-a", 2, now, accepting) {
		t.Fatal("a batch of a new origin was refused")
	}
	if batches.Judge("acct", "run-a", 2, now, accepting) || batches.Judge("acct", "run-a", 1, now, accepting) {
		t.Fatal("a batch at or below the highest origin passed again")
	}
	if !batches.Judge("acct", "run-b", 1, now, accepting) {
		t.Fatal("the first batch of a new run was refused")
	}
	if !batches.Judge("other", "run-a", 1, now, accepting) {
		t.Fatal("one account's origin refused another account's batch")
	}
}

func TestABatchResentOnManySocketsAtOnceIsAcceptedOnce(t *testing.T) {
	const sockets, origins = 8, 100
	batches := NewBatches(time.Minute)
	now := time.Now()
	for origin := int64(1); origin <= origins; origin++ {
		var accepted atomic.Int64
		var group sync.WaitGroup
		for range sockets {
			group.Go(func() {
				batches.Judge("acct", "run-a", origin, now, func() bool {
					accepted.Add(1)
					return true
				})
			})
		}
		group.Wait()
		if accepted.Load() != 1 {
			t.Fatalf("origin %d was accepted %d times, want 1", origin, accepted.Load())
		}
	}
}

func TestAResendWaitsForTheJudgementOfItsFirstCopyAndIsJudgedAfterItsRefusal(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	judging, refuse := make(chan struct{}), make(chan struct{})
	go batches.Judge("acct", "run-a", 1, now, func() bool {
		close(judging)
		<-refuse
		return false
	})
	<-judging

	resent := make(chan bool, 1)
	go func() { resent <- batches.Judge("acct", "run-a", 1, now, accepting) }()
	select {
	case <-resent:
		t.Fatal("the resend was answered while its first copy was judged")
	case <-time.After(50 * time.Millisecond):
	}
	if !batches.Judge("other", "run-a", 1, now, accepting) {
		t.Fatal("one account's judgement held another account's batch")
	}

	close(refuse)
	if !<-resent {
		t.Fatal("the resend of a refused batch was held as a duplicate")
	}
	if batches.Judge("acct", "run-a", 1, now, accepting) {
		t.Fatal("the accepted resend passed a second time")
	}
}

func TestABatchWithoutAnOriginOrAccountAlwaysPasses(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	var judged int
	count := func() bool {
		judged++
		return true
	}

	for range 2 {
		if !batches.Judge("", "run-a", 1, now, count) || !batches.Judge("acct", "", 1, now, count) || !batches.Judge("acct", "run-a", 0, now, count) {
			t.Fatal("a batch with no account, run or origin was refused")
		}
	}
	if judged != 6 {
		t.Fatalf("%d of 6 batches with no account, run or origin were judged", judged)
	}
	if batches.Count() != 0 {
		t.Fatal("a batch with no origin left a mark")
	}
}

func TestARefusedBatchIsFreshAgainAndAnOlderOneStaysHeld(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Judge("acct", "run-a", 3, now, accepting)

	if !batches.Judge("acct", "run-a", 4, now, refusing) || !batches.Judge("acct", "run-a", 4, now, accepting) {
		t.Fatal("a refused batch was held as a duplicate on its resend")
	}
	if batches.Judge("acct", "run-a", 3, now, accepting) {
		t.Fatal("a refusal let an older origin pass")
	}
}

func TestARefusalOfAnotherBatchLeavesTheMark(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Judge("acct", "run-a", 5, now, accepting)

	batches.Judge("acct", "run-a", 6, now, refusing)
	batches.Judge("acct", "run-b", 5, now, refusing)
	batches.Judge("other", "run-a", 5, now, refusing)
	if batches.Judge("acct", "run-a", 5, now, accepting) {
		t.Fatal("a refusal of another origin, run or account moved the mark")
	}
}

func TestAMarkAgesOutAfterItsWindow(t *testing.T) {
	batches := NewBatches(time.Minute)
	now := time.Now()
	batches.Judge("acct", "run-a", 5, now, accepting)

	later := now.Add(3 * time.Minute)
	if !batches.Judge("acct", "run-a", 5, later, accepting) {
		t.Fatal("a mark outlived its window")
	}
}
