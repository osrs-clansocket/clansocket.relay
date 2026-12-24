package throttling

import (
	"crypto/sha256"
	"strconv"
	"strings"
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
	_, present := limiter.entries[sha256.Sum256([]byte("clan-a"))]
	limiter.mu.Unlock()
	if present {
		t.Fatal("an idle key was not evicted")
	}
}

func TestKeyedLimiterHoldsNoMoreKeysThanItsCount(t *testing.T) {
	now := time.Now()
	limiter := NewKeyedLimiter(1, 1, time.Second)
	limiter.most = 3

	for i := 0; i < 3; i++ {
		if !limiter.Allow(strings.Repeat("k", 4096)+strconv.Itoa(i), now) {
			t.Fatalf("key %d under the count was refused", i)
		}
	}
	if limiter.Allow("past-the-count", now) {
		t.Fatal("a new key past the count was allowed")
	}
	limiter.mu.Lock()
	held := len(limiter.entries)
	limiter.mu.Unlock()
	if held != 3 {
		t.Fatalf("the limiter holds %d keys past its count of 3", held)
	}
	if !limiter.Allow("after-the-idle", now.Add(2*time.Second)) {
		t.Fatal("a new key was refused after the idle keys left")
	}
}
