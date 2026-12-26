package schedulers

import (
	"context"
	"time"
)

type Pruned interface {
	Prune(now time.Time)
}

type Pruning struct {
	Interval time.Duration
	Held     []Pruned
}

func (p Pruning) Run(ctx context.Context) {
	ticker := time.NewTicker(p.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, held := range p.Held {
				held.Prune(now)
			}
		}
	}
}
