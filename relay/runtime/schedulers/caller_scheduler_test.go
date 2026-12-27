package schedulers

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"relay/core/constants"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

const (
	addressPromise = 10 * time.Minute
	markPromise    = 20 * time.Minute
)

func TestIdleMarksLeaveWithNoFurtherRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		callers := throttling.NewKeyedLimiter(constants.PromptBurst, constants.PromptRefill, constants.LimiterIdle)
		batches := state.NewBatches(constants.BatchWindow)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go Pruning{Interval: constants.PruneInterval, Held: []Pruned{callers, batches}}.Run(ctx)

		callers.Allow("192.0.2.1", time.Now())
		batches.Judge("account", "run", 1, time.Now(), func() bool { return true })
		if callers.Count() != 1 || batches.Count() != 1 {
			t.Fatal("a caller or a batch left no mark to clear")
		}

		time.Sleep(addressPromise)
		synctest.Wait()
		if held := callers.Count(); held != 0 {
			t.Errorf("%d callers are held after %s with no request", held, addressPromise)
		}
		time.Sleep(markPromise - addressPromise)
		synctest.Wait()
		if held := batches.Count(); held != 0 {
			t.Errorf("%d delivery marks are held after %s with no batch", held, markPromise)
		}
	})
}

func TestAReturningCallerKeepsItsSpentShare(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		callers := throttling.NewKeyedLimiter(1, 0, constants.LimiterIdle)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go Pruning{Interval: constants.PruneInterval, Held: []Pruned{callers}}.Run(ctx)

		if !callers.Allow("192.0.2.1", time.Now()) {
			t.Fatal("the first request was refused")
		}
		for range 20 {
			time.Sleep(time.Minute)
			if callers.Allow("192.0.2.1", time.Now()) {
				t.Fatal("the timer gave a returning caller a new share")
			}
		}
	})
}
