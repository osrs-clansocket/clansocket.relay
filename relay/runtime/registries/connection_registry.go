package registries

import (
	"sync"
	"time"

	"relay/runtime/adapters"
	"relay/runtime/state"
)

type Line struct {
	Wire       *adapters.Connection
	Session    *state.Session
	Subscriber *state.Subscription
	flushes    chan chan struct{}
}

func NewSessionLine(wire *adapters.Connection, sess *state.Session) *Line {
	return &Line{Wire: wire, Session: sess, flushes: make(chan chan struct{})}
}

func NewSubscriberLine(wire *adapters.Connection, sub *state.Subscription) *Line {
	return &Line{Wire: wire, Subscriber: sub, flushes: make(chan chan struct{})}
}

func (l *Line) Flushes() <-chan chan struct{} {
	return l.flushes
}

func (l *Line) Flushed(within time.Duration) bool {
	timer := time.NewTimer(within)
	defer timer.Stop()
	done := make(chan struct{})
	select {
	case l.flushes <- done:
	case <-timer.C:
		return false
	}
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

type Connections struct {
	mu      sync.Mutex
	turn    *sync.Cond
	lines   map[*Line]struct{}
	proving int
	asking  int
	isHeld  bool
	isEnded bool
}

func NewConnections() *Connections {
	c := &Connections{lines: make(map[*Line]struct{})}
	c.turn = sync.NewCond(&c.mu)
	return c
}

func (c *Connections) Open(line *Line) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines[line] = struct{}{}
}

func (c *Connections) Close(line *Line) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.lines, line)
}

func (c *Connections) Prove() (func(), bool) {
	if c == nil {
		return func() {}, true
	}
	return c.entered(&c.proving)
}

func (c *Connections) Ask() (func(), bool) {
	return c.entered(&c.asking)
}

func (c *Connections) entered(count *int) (func(), bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.isHeld && !c.isEnded {
		c.turn.Wait()
	}
	if c.isEnded {
		return func() {}, false
	}
	*count++
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			*count--
			c.turn.Broadcast()
		})
	}, true
}

func (c *Connections) Hold(asked, proved time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !adapters.Settled(c.turn, asked, func() bool { return c.asking == 0 }) {
		return false
	}
	c.isHeld = true
	adapters.Settled(c.turn, proved, func() bool { return c.proving == 0 })
	return true
}

func (c *Connections) Free() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isHeld = false
	c.turn.Broadcast()
}

func (c *Connections) End() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isEnded = true
	c.turn.Broadcast()
}

func (c *Connections) Proving() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.proving
}

func (c *Connections) Lines() []*Line {
	c.mu.Lock()
	defer c.mu.Unlock()
	subscribers := make([]*Line, 0, len(c.lines))
	sessions := make([]*Line, 0, len(c.lines))
	for line := range c.lines {
		if line.Subscriber != nil {
			subscribers = append(subscribers, line)
		} else {
			sessions = append(sessions, line)
		}
	}
	return append(subscribers, sessions...)
}
