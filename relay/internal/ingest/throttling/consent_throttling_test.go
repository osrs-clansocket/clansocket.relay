package throttling

import (
	"testing"
	"time"
)

func TestKeyedLimiterCapsPerKey(t *testing.T) {
	now := time.Now()
	limiter := NewKeyedLimiter(3, 1, time.Minute)

	for i := 0; i < 3; i++ {
		if !limiter.Allow("clan-a", now) {
			t.Fatalf("burst request %d was refused under the cap", i)
		}
	}
	if limiter.Allow("clan-a", now) {
		t.Fatal("a fourth request in the burst was allowed past the cap")
	}
	if !limiter.Allow("clan-b", now) {
		t.Fatal("a different key was throttled by another key's budget")
	}
}

func TestKeyedLimiterRefillsOverTime(t *testing.T) {
	now := time.Now()
	limiter := NewKeyedLimiter(1, 1, time.Minute)

	if !limiter.Allow("clan-a", now) {
		t.Fatal("the first request was refused")
	}
	if limiter.Allow("clan-a", now) {
		t.Fatal("a second immediate request was allowed")
	}
	if !limiter.Allow("clan-a", now.Add(2*time.Second)) {
		t.Fatal("the bucket did not refill after the window elapsed")
	}
}

func TestKeyedLimiterEvictsIdleKeys(t *testing.T) {
	now := time.Now()
	limiter := NewKeyedLimiter(1, 1, time.Second)

	limiter.Allow("clan-a", now)
	limiter.Allow("clan-b", now.Add(2*time.Second))

	limiter.mu.Lock()
	_, present := limiter.entries["clan-a"]
	limiter.mu.Unlock()
	if present {
		t.Fatal("an idle key was not evicted")
	}
}
