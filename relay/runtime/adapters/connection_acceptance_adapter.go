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

	"github.com/coder/websocket"
)

const keyBytes = 16

var errNoGiver = errors.New("the web server gives no connection away")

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
	ahead, _ := buffered.Peek(buffered.Reader.Buffered())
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
