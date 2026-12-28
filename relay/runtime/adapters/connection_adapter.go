package adapters

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/coder/websocket"

	"relay/core/parsers"
)

const (
	readBytes = 4096
	keyBytes  = 16
)

var (
	ErrGiven    = errors.New("the connection was given to another relay")
	ErrUnrested = errors.New("the connection is inside a message")
	errNoGiver  = errors.New("the web server gives no connection away")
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

func Accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, *Connection, error) {
	giver := &giver{ResponseWriter: w}
	conn, err := websocket.Accept(giver, r, nil)
	return conn, giver.given, err
}

func Receive(file *os.File, rest []byte) (*websocket.Conn, *Connection, error) {
	raw, err := net.FileConn(file)
	_ = file.Close()
	if err != nil {
		return nil, nil, err
	}
	key := make([]byte, keyBytes)
	_, _ = rand.Read(key)
	request := &http.Request{Method: http.MethodGet, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{
		"Connection":            {"Upgrade"},
		"Upgrade":               {"websocket"},
		"Sec-Websocket-Version": {"13"},
		"Sec-Websocket-Key":     {base64.StdEncoding.EncodeToString(key)},
	}}
	held := newConnection(raw, rest)
	conn, err := websocket.Accept(&receiver{held: held, header: http.Header{}}, request, nil)
	if err != nil {
		_ = held.Close()
		return nil, nil, err
	}
	return conn, held, nil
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
	return c.settled(within, func() bool { return c.isResting })
}

func (c *Connection) HoldWrites(within time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holdsOut = true
	return c.settled(within, func() bool { return !c.isWriting && c.out.AtEnd() })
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

func (c *Connection) settled(within time.Duration, holds func() bool) bool {
	ends := time.Now().Add(within)
	timer := time.AfterFunc(within, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.turn.Broadcast()
	})
	defer timer.Stop()
	for !holds() {
		if c.isClosed || !time.Now().Before(ends) {
			return false
		}
		c.turn.Wait()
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

type giver struct {
	http.ResponseWriter
	given *Connection
}

func (g *giver) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	source, ok := g.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errNoGiver
	}
	raw, buffered, err := source.Hijack()
	if err != nil {
		return nil, nil, err
	}
	ahead, _ := buffered.Reader.Peek(buffered.Reader.Buffered())
	g.given = newConnection(raw, bytes.Clone(ahead))
	return g.given, streams(g.given), nil
}

type receiver struct {
	held   *Connection
	header http.Header
}

func (r *receiver) Header() http.Header { return r.header }

func (r *receiver) Write(p []byte) (int, error) { return len(p), nil }

func (r *receiver) WriteHeader(int) {}

func (r *receiver) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return r.held, streams(r.held), nil
}

func streams(c *Connection) *bufio.ReadWriter {
	return bufio.NewReadWriter(bufio.NewReader(c), bufio.NewWriter(c))
}
