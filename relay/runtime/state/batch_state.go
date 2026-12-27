package state

import (
	"sync"
	"time"
)

type batchMark struct {
	judging sync.Mutex
	run     string
	origin  int64
	seenAt  int64
}

type Batches struct {
	mu       sync.Mutex
	window   time.Duration
	prunedAt int64
	marks    map[string]*batchMark
}

func NewBatches(window time.Duration) *Batches {
	return &Batches{window: window, marks: make(map[string]*batchMark)}
}

func (b *Batches) Judge(account, run string, origin int64, now time.Time, accepts func() bool) bool {
	if account == "" || run == "" || origin <= 0 {
		accepts()
		return true
	}
	mark := b.seen(account, now)
	mark.judging.Lock()
	defer mark.judging.Unlock()
	if mark.run == run && origin <= mark.origin {
		return false
	}
	if accepts() {
		mark.run, mark.origin = run, origin
	}
	return true
}

func (b *Batches) seen(account string, now time.Time) *batchMark {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pruneDue(now)
	mark, ok := b.marks[account]
	if !ok {
		mark = &batchMark{}
		b.marks[account] = mark
	}
	mark.seenAt = now.UnixMilli()
	return mark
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
