package registries

import "sync"

type Pending[T any] struct {
	mu      sync.Mutex
	entries map[int64]T
	next    int64
}

func NewPending[T any]() *Pending[T] {
	return &Pending[T]{entries: make(map[int64]T)}
}

func (p *Pending[T]) Open(entry T) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next++
	p.entries[p.next] = entry
	return p.next
}

func (p *Pending[T]) Cancel(id int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.entries, id)
}

func (p *Pending[T]) Take(id int64, admits func(T) bool) (T, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[id]
	if !ok || !admits(entry) {
		return entry, false
	}
	delete(p.entries, id)
	return entry, true
}
