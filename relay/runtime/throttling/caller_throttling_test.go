package throttling

import (
	"crypto/sha256"
	"strconv"
	"strings"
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
	limiter.Prune(now.Add(2 * time.Second))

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
	later := now.Add(2 * time.Second)
	if limiter.Allow("before-the-timer", later) || limiter.Count() != 3 {
		t.Fatal("a new key cleared the full store in place of the timer")
	}
	limiter.Prune(later)
	if !limiter.Allow("after-the-timer", later) {
		t.Fatal("a new key was refused after the idle keys left")
	}
}

func TestACallerPastItsShareTakesNothingFromTheTarget(t *testing.T) {
	now := time.Now()
	prompts := NewPromptLimiter(NewKeyedLimiter(3, 0, time.Minute), NewKeyedLimiter(5, 0, time.Minute))

	passed := 0
	for range 20 {
		if prompts.Allow("192.0.2.1", "clan-a", now) {
			passed++
		}
	}
	if passed != 3 {
		t.Fatalf("one address passed %d prompts, want its share of 3", passed)
	}
	if !prompts.Allow("192.0.2.1", "clan-b", now) {
		t.Fatal("an address past its share for one clan was refused for another")
	}
	for i := range 2 {
		if !prompts.Allow("192.0.2.2", "clan-a", now) {
			t.Fatalf("prompt %d of a second address was refused while the clan had a share left", i)
		}
	}
	if prompts.Allow("192.0.2.3", "clan-a", now) {
		t.Fatal("a sixth prompt passed the clan's own limit of 5")
	}
}

func TestAFullStoreOfAddressesCountsByTheWiderNetwork(t *testing.T) {
	now := time.Now()
	limiter := NewAddressLimiter(2, 0, time.Minute)
	limiter.near.most = 1

	if !limiter.Allow("2001:db8:1:1::/64", now) {
		t.Fatal("the address that fills the store was refused")
	}
	passed := 0
	for i := range 10 {
		if limiter.Allow("2001:db8:1:"+strconv.Itoa(i+2)+"::/64", now) {
			passed++
		}
	}
	if passed != 2 {
		t.Fatalf("one wide network passed %d calls over a full store, want its burst of 2", passed)
	}
	if !limiter.Allow("2001:db8:2:1::/64", now) {
		t.Fatal("an address of another network was refused by a full store")
	}
	if !limiter.Allow("2001:db8:1:1::/64", now) {
		t.Fatal("an address with a place in the store lost its own share")
	}
}

func TestAFullStoreOfCallersLeavesTheTargetsLimitInForce(t *testing.T) {
	now := time.Now()
	callers := NewKeyedLimiter(1, 0, time.Minute)
	callers.most = 1
	prompts := NewPromptLimiter(callers, NewKeyedLimiter(2, 0, time.Minute))

	if !prompts.Allow("192.0.2.1", "clan-a", now) {
		t.Fatal("the first caller was refused")
	}
	for i := range 2 {
		if !prompts.Allow("192.0.2.2", "clan-b", now) {
			t.Fatalf("prompt %d was refused by a full store of callers", i)
		}
	}
	if prompts.Allow("192.0.2.2", "clan-b", now) {
		t.Fatal("a full store of callers lifted the clan's own limit")
	}
}
