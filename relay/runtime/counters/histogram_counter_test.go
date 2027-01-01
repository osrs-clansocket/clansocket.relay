package counters_test

import (
	"testing"

	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/signals"
)

const (
	hour  = counters.RecentSlots * counters.RecentSlotSeconds
	start = int64(1_800_000_000)
)

func recent() *counters.Recent {
	return counters.NewRecent(signals.NewPulse(), 10, 100, 1000)
}

func observed(r *counters.Recent, times int, value float64, second int64) {
	for range times {
		r.Observe(value, second)
	}
}

func share(t *testing.T, r *counters.Recent, part float64, second int64) float64 {
	t.Helper()
	read := r.Quantiles(second, part)
	if len(read) != 1 || read[0] == nil {
		t.Fatalf("the share %v at %d reads nothing", part, second)
	}
	return *read[0]
}

func TestASlowHourLeavesTheShareOnceItIsOver(t *testing.T) {
	r := recent()
	observed(r, 500, 900, start)
	observed(r, 100, 5, start+counters.RecentSlotSeconds)
	if got := share(t, r, 0.95, start+counters.RecentSlotSeconds); got != 1000 {
		t.Errorf("within the hour the share is %v, want 1000", got)
	}
	if got := share(t, r, 0.95, start+hour); got != 10 {
		t.Errorf("an hour later the share is %v, want 10", got)
	}
	if read := r.Quantiles(start+2*hour, 0.95); read[0] != nil {
		t.Errorf("after an hour without an answer the share is %v, want none", *read[0])
	}
}

func TestAPlaceTakenAgainForgetsTheHourBefore(t *testing.T) {
	r := recent()
	observed(r, 500, 900, start)
	observed(r, 1, 5, start+hour)
	if got := share(t, r, 0.99, start+hour); got != 10 {
		t.Errorf("the share is %v, want 10", got)
	}
	observed(r, 500, 900, start)
	if got := share(t, r, 0.99, start+hour); got != 10 {
		t.Errorf("a late answer of the hour before changes the share to %v, want 10", got)
	}
}

func TestTheNextRelayTakesTheHourAndAddsToIt(t *testing.T) {
	former, next := recent(), recent()
	observed(former, 3, 5, start)
	observed(next, 1, 900, start)
	next.Take(former.Slots())
	if got := share(t, next, 0.75, start); got != 10 {
		t.Errorf("three of four answers took at most %v, want 10", got)
	}
	if got := share(t, next, 0.76, start); got != 1000 {
		t.Errorf("the fourth answer took at most %v, want 1000", got)
	}
}

func TestAPassedHourThatDoesNotFitIsLeftOut(t *testing.T) {
	r := recent()
	r.Take(nil)
	r.Take([]types.RecentSlot{{Period: start / counters.RecentSlotSeconds, Counts: []uint64{9}}, {Period: -1, Counts: []uint64{9, 9, 9, 9}}})
	if read := r.Quantiles(start, 0.5); read[0] != nil {
		t.Errorf("the share is %v, want none", *read[0])
	}
}
