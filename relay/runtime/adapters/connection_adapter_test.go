package adapters

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const (
	patience  = 10 * time.Second
	wholeSize = 20000
)

func echo(ctx context.Context, conn *websocket.Conn, by string) {
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		number, _, _ := strings.Cut(string(data), " ")
		if conn.Write(ctx, kind, []byte(by+" "+number+" "+fmt.Sprint(len(data)))) != nil {
			return
		}
	}
}

type ground struct {
	client *websocket.Conn
	server *Connection
	ended  chan struct{}
}

func grounded(t *testing.T) ground {
	t.Helper()
	servers, ended := make(chan *Connection, 1), make(chan struct{})
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, held, err := Accept(w, r)
		if err != nil {
			return
		}
		conn.SetReadLimit(1 << 20)
		servers <- held
		echo(context.Background(), conn, "first")
		_ = conn.CloseNow()
		close(ended)
	}))
	t.Cleanup(service.Close)
	client, _, err := websocket.Dial(t.Context(), service.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.CloseNow() })
	return ground{client: client, server: <-servers, ended: ended}
}

func (g ground) stream(t *testing.T, count int) (<-chan string, *sync.WaitGroup) {
	t.Helper()
	answers, sent := make(chan string, count), &sync.WaitGroup{}
	sent.Go(func() {
		for i := range count {
			text := fmt.Sprintf("%d %s", i, strings.Repeat("x", (i%4)*wholeSize/3))
			if err := g.client.Write(context.Background(), websocket.MessageText, []byte(text)); err != nil {
				t.Errorf("message %d is not sent: %v", i, err)
				return
			}
		}
	})
	go func() {
		defer close(answers)
		for range count {
			ctx, cancel := context.WithTimeout(context.Background(), patience)
			_, data, err := g.client.Read(ctx)
			cancel()
			if err != nil {
				t.Errorf("an answer is missing: %v", err)
				return
			}
			answers <- string(data)
		}
	}()
	return answers, sent
}

func inOrder(t *testing.T, answers <-chan string) map[string]int {
	t.Helper()
	by, next := map[string]int{}, 0
	for answer := range answers {
		var name string
		var number, size int
		if _, err := fmt.Sscan(answer, &name, &number, &size); err != nil || number != next {
			t.Fatalf("answer %d reads %q (%v)", next, answer, err)
		}
		if want := len(fmt.Sprint(number)) + 1 + (number%4)*wholeSize/3; size != want {
			t.Fatalf("message %d arrives with %d bytes, want %d", number, size, want)
		}
		by[name]++
		next++
	}
	return by
}

func TestAConnectionGoesOnWhereAHandoverFails(t *testing.T) {
	g := grounded(t)
	answers, sent := g.stream(t, 400)
	for range 5 {
		if !g.server.HoldReads(patience) || !g.server.HoldWrites(patience) {
			t.Fatal("the connection comes to no rest")
		}
		file, _, err := g.server.File()
		if err != nil {
			t.Fatal(err)
		}
		_ = file.Close()
		g.server.Resume()
	}
	by := inOrder(t, answers)
	sent.Wait()
	if by["first"] != 400 {
		t.Errorf("the answers come from %v", by)
	}
}

func TestNoConnectionIsGivenBeforeItRests(t *testing.T) {
	g := grounded(t)
	if _, _, err := g.server.File(); !errors.Is(err, ErrUnrested) {
		t.Errorf("a running connection answers %v", err)
	}
	if !g.server.HoldReads(patience) {
		t.Fatal("the connection comes to no rest")
	}
	if _, _, err := g.server.File(); !errors.Is(err, ErrUnrested) {
		t.Errorf("a connection that may still write answers %v", err)
	}
	_ = g.server.Close()
	<-g.ended
	if g.server.HoldReads(patience) {
		t.Error("a closed connection rests")
	}
	if _, _, err := g.server.File(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("a closed connection answers %v", err)
	}
}

func TestAMessageThatNeverEndsHoldsNoHandover(t *testing.T) {
	near, far := net.Pipe()
	t.Cleanup(func() { _, _ = near.Close(), far.Close() })
	held := newConnection(near, nil)
	go func() { _, _ = far.Write([]byte{0x81, 0x85, 0}) }()
	started := make(chan struct{})
	go func() {
		_, _ = held.Read(make([]byte, 16))
		close(started)
		_, _ = held.Read(make([]byte, 16))
	}()
	<-started
	if held.HoldReads(50 * time.Millisecond) {
		t.Error("a connection inside a message rests")
	}
}
