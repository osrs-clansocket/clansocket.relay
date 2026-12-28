package state

import (
	"sync"
	"time"

	"relay/core/types"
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

func (b *Batches) State() []types.BatchMark {
	b.mu.Lock()
	defer b.mu.Unlock()
	held := make([]types.BatchMark, 0, len(b.marks))
	for account, mark := range b.marks {
		mark.judging.Lock()
		held = append(held, types.BatchMark{Account: account, Run: mark.run, Origin: mark.origin, SeenAt: mark.seenAt})
		mark.judging.Unlock()
	}
	return held
}

func (b *Batches) Take(held []types.BatchMark) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, mark := range held {
		b.marks[mark.Account] = &batchMark{run: mark.Run, origin: mark.Origin, seenAt: mark.SeenAt}
	}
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
