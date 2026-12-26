package state

import (
	"sync"
	"time"
)

type batchMark struct {
	run    string
	origin int64
	seenAt int64
}

type Batches struct {
	mu       sync.Mutex
	window   time.Duration
	prunedAt int64
	marks    map[string]batchMark
}

func NewBatches(window time.Duration) *Batches {
	return &Batches{window: window, marks: make(map[string]batchMark)}
}

func (b *Batches) Fresh(account, run string, origin int64, now time.Time) bool {
	if account == "" || run == "" || origin <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pruneDue(now)
	held, ok := b.marks[account]
	if ok && held.run == run && origin <= held.origin {
		held.seenAt = now.UnixMilli()
		b.marks[account] = held
		return false
	}
	b.marks[account] = batchMark{run: run, origin: origin, seenAt: now.UnixMilli()}
	return true
}

func (b *Batches) Release(account, run string, origin int64) {
	if account == "" || run == "" || origin <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	held, ok := b.marks[account]
	if !ok || held.run != run || held.origin != origin {
		return
	}
	held.origin = origin - 1
	b.marks[account] = held
}

func (b *Batches) Count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.marks)
}

func (b *Batches) Prune(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pruneLocked(now)
}

func (b *Batches) pruneDue(now time.Time) {
	if now.UnixMilli()-b.prunedAt >= b.window.Milliseconds() {
		b.pruneLocked(now)
	}
}

func (b *Batches) pruneLocked(now time.Time) {
	b.prunedAt = now.UnixMilli()
	cutoff := b.prunedAt - b.window.Milliseconds()
	for account, mark := range b.marks {
		if mark.seenAt < cutoff {
			delete(b.marks, account)
		}
	}
}
