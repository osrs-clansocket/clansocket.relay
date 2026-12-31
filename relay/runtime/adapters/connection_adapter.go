package adapters

import (
	"bytes"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"relay/core/parsers"
)

const readBytes = 4096

var (
	ErrGiven    = errors.New("the connection was given to another relay")
	ErrUnrested = errors.New("the connection is inside a message")
	errNoFile   = errors.New("the connection has no descriptor to give")
)

type Connection struct {
	net.Conn
	mu        sync.Mutex
	turn      *sync.Cond
	in        parsers.MessageBounds
	out       parsers.MessageBounds
	rest      []byte
	holdsIn   bool
	holdsOut  bool
	isResting bool
	isWriting bool
	isGiven   bool
	isClosed  bool
}

func newConnection(conn net.Conn, rest []byte) *Connection {
	c := &Connection{Conn: conn, rest: rest}
	c.turn = sync.NewCond(&c.mu)
	return c
}

func (c *Connection) Read(p []byte) (int, error) {
	for {
		if err := c.rested(); err != nil {
			return 0, err
		}
		if len(c.rest) > 0 {
			return c.handed(p), nil
		}
		buffer := make([]byte, readBytes)
		n, err := c.Conn.Read(buffer)
		c.keep(buffer[:n])
		if n == 0 && !errors.Is(err, os.ErrDeadlineExceeded) {
			return 0, err
		}
	}
}

func (c *Connection) Write(p []byte) (int, error) {
	c.mu.Lock()
	for c.holdsOut && c.out.AtEnd() && !c.isGiven && !c.isClosed {
		c.turn.Wait()
	}
	if err := c.ended(); err != nil {
		c.mu.Unlock()
		return 0, err
	}
	c.isWriting = true
	c.mu.Unlock()

	n, err := c.Conn.Write(p)

	c.mu.Lock()
	defer c.mu.Unlock()
	for sent := p[:n]; len(sent) > 0; {
		sent = sent[c.out.Next(sent):]
	}
	c.isWriting = false
	c.turn.Broadcast()
	return n, err
}

func (c *Connection) Close() error {
	c.mu.Lock()
	c.isClosed = true
	c.turn.Broadcast()
	c.mu.Unlock()
	return c.Conn.Close()
}

func (c *Connection) HoldReads(within time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holdsIn = true
	_ = c.SetReadDeadline(time.Now())
	return Settled(c.turn, within, func() bool { return c.isResting || c.isClosed }) && !c.isClosed
}

func (c *Connection) HoldWrites(within time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holdsOut = true
	return Settled(c.turn, within, func() bool { return !c.isWriting && c.out.AtEnd() || c.isClosed }) && !c.isClosed
}

func (c *Connection) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holdsIn, c.holdsOut = false, false
	_ = c.SetReadDeadline(time.Time{})
	c.turn.Broadcast()
}

func (c *Connection) File() (*os.File, []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ended(); err != nil {
		return nil, nil, err
	}
	if !c.isResting || !c.holdsOut || c.isWriting || !c.out.AtEnd() {
		return nil, nil, ErrUnrested
	}
	source, ok := c.Conn.(interface{ File() (*os.File, error) })
	if !ok {
		return nil, nil, errNoFile
	}
	file, err := source.File()
	return file, bytes.Clone(c.rest), err
}

func (c *Connection) Give() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isGiven = true
	c.turn.Broadcast()
}

func (c *Connection) IsGiven() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isGiven
}

func Settled(turn *sync.Cond, within time.Duration, holds func() bool) bool {
	ends := time.Now().Add(within)
	timer := time.AfterFunc(within, func() {
		turn.L.Lock()
		defer turn.L.Unlock()
		turn.Broadcast()
	})
	defer timer.Stop()
	for !holds() {
		if !time.Now().Before(ends) {
			return false
		}
		turn.Wait()
	}
	return true
}

func (c *Connection) ended() error {
	if c.isGiven {
		return ErrGiven
	}
	if c.isClosed {
		return net.ErrClosed
	}
	return nil
}

func (c *Connection) rested() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.holdsIn && c.in.AtEnd() && !c.isGiven && !c.isClosed {
		c.isResting = true
		c.turn.Broadcast()
		c.turn.Wait()
	}
	c.isResting = false
	return c.ended()
}

func (c *Connection) handed(p []byte) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.in.Next(c.rest[:min(len(p), len(c.rest))])
	copy(p, c.rest[:n])
	c.rest = c.rest[n:]
	return n
}

func (c *Connection) keep(read []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rest = read
	_ = c.SetReadDeadline(time.Time{})
}
