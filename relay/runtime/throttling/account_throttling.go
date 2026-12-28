package throttling

import "sync"

type AccountCap struct {
	mu    sync.Mutex
	limit int
	open  map[string]int
}

func NewAccountCap(limit int) *AccountCap {
	return &AccountCap{limit: limit, open: make(map[string]int)}
}

func (c *AccountCap) Acquire(accountHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.open[accountHash] >= c.limit {
		return false
	}
	c.open[accountHash]++
	return true
}

func (c *AccountCap) Take(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open[key]++
}

func (c *AccountCap) Held(key string) (func(), bool) {
	if !c.Acquire(key) {
		return nil, false
	}
	var once sync.Once
	return func() { once.Do(func() { c.Release(key) }) }, true
}

func (c *AccountCap) Release(accountHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.open[accountHash]--
	if c.open[accountHash] <= 0 {
		delete(c.open, accountHash)
	}
}
