package signals

import "sync/atomic"

type Pulse struct {
	dirty  atomic.Bool
	notify chan struct{}
}

func NewPulse() *Pulse {
	return &Pulse{notify: make(chan struct{}, 1)}
}

func (p *Pulse) Mark() {
	if p == nil || p.dirty.Load() {
		return
	}
	p.dirty.Store(true)
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Pulse) Changes() <-chan struct{} {
	return p.notify
}

func (p *Pulse) Settle() {
	p.dirty.Store(false)
}
