package listeners

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/coordinators"
	"relay/runtime/fixtures"
)

const (
	relayClan = "clan-1"
	plugins   = 20
	batches   = 100
)

type givenAnswer struct {
	given coordinators.Given
	err   error
}

func giving(giver coordinators.Giver, passage *adapters.Passage) <-chan givenAnswer {
	answer := make(chan givenAnswer, 1)
	go func() {
		given, err := giver.Give(passage)
		answer <- givenAnswer{given, err}
	}()
	return answer
}

func openPlugin(ctx context.Context, t *testing.T, address, account string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, "ws://"+address+"/data", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	send(ctx, t, conn, batch(1, identityEvent(account, account, relayClan, "Owner")))
	return conn
}

func numbered(seq int) map[string]any {
	return batch(seq, map[string]any{"type": "xp_gained", "number": seq})
}

func TestEachEventArrivesOnceAcrossTwoRelays(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	authority := fixtures.Authority(t)
	consumerKey, consumerPriv := fixtures.Consumer(t)
	grant := fixtures.Grant(authority, consumerKey, relayClan)
	listener := fixtures.Listener(t)
	address := listener.Addr().String()
	former, next := newRelay(authority), newRelay(authority)
	former.startedAtMs = 42
	srv := former.serve(t, listener)
	consumer := subscribeOK(ctx, t, "http://"+address, relayClan, grant, consumerPriv)
	defer func() { _ = consumer.CloseNow() }()
	waitFor(t, func() bool { return former.subscribers.Count() == 1 })

	var sending sync.WaitGroup
	for number := range plugins {
		conn := openPlugin(ctx, t, address, fmt.Sprintf("h-%d", number))
		go func() {
			for {
				if _, _, err := conn.Read(ctx); err != nil {
					return
				}
			}
		}()
		sending.Go(func() {
			for seq := 2; seq < batches+2; seq++ {
				send(ctx, t, conn, numbered(seq))
				time.Sleep(time.Millisecond)
			}
		})
	}
	waitFor(t, func() bool { return len(former.connections.Lines()) == plugins+1 && former.connections.Proving() == 0 })

	givingEnd, takingEnd := fixtures.Passages(t)
	answer := giving(former.giver(listener), givingEnd)
	taken, err := next.taker().Take(takingEnd)
	if err != nil {
		t.Fatal(err)
	}
	if next.startedAtMs != 42 {
		t.Fatalf("the next relay counts from %d", next.startedAtMs)
	}
	taken.Run(ctx)
	if gave := <-answer; gave.err != nil || gave.given.Passed != plugins+1 || gave.given.Left != 0 {
		t.Fatalf("the former relay gave %+v: %v", gave.given, gave.err)
	}
	_ = srv.Close()
	next.serve(t, taken.Listener)

	last, err := fixtures.Numbers(ctx, consumer, plugins*batches)
	if err != nil {
		t.Fatal(err)
	}
	sending.Wait()
	if len(last) != plugins {
		t.Fatalf("events of %d plugins arrived", len(last))
	}
	if former.subscribers.Dropped()+next.subscribers.Dropped() != 0 {
		t.Fatal("an event was dropped")
	}
	another := subscribeOK(ctx, t, "http://"+address, relayClan, grant, consumerPriv)
	defer func() { _ = another.CloseNow() }()
	waitFor(t, func() bool { return next.subscribers.Count() == 2 })
}

func TestAHandoverThatFailsLeavesTheRunningRelayWhole(t *testing.T) {
	other := types.RelayPart{Kind: types.PartAsk, Version: types.RelayStateVersion + 1}
	asked := types.RelayPart{Kind: types.PartAsk, Version: types.RelayStateVersion}
	for name, taking := range map[string]struct {
		isAsking bool
		take     func(*adapters.Passage) error
	}{
		"another form": {take: func(p *adapters.Passage) error { return p.Send(other, nil, time.Second) }},
		"an open request": {isAsking: true, take: func(p *adapters.Passage) error {
			return p.Send(asked, nil, time.Second)
		}},
		"an end after the first part": {take: func(p *adapters.Passage) error {
			_ = p.Send(asked, nil, time.Second)
			_, file, err := p.Receive(5 * time.Second)
			_ = file.Close()
			return errors.Join(err, p.Close())
		}},
		"another count": {take: func(p *adapters.Passage) error {
			_ = p.Send(asked, nil, time.Second)
			for {
				part, file, err := p.Receive(5 * time.Second)
				_ = file.Close()
				if err != nil {
					return err
				}
				if part.Kind == types.PartWhole {
					return p.Send(types.RelayPart{Kind: types.PartReady, Count: part.Count + 1}, nil, time.Second)
				}
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			authority := fixtures.Authority(t)
			consumerKey, consumerPriv := fixtures.Consumer(t)
			listener := fixtures.Listener(t)
			address := listener.Addr().String()
			relay := newRelay(authority)
			relay.serve(t, listener)
			consumer := subscribeOK(ctx, t, "http://"+address, relayClan, fixtures.Grant(authority, consumerKey, relayClan), consumerPriv)
			defer func() { _ = consumer.CloseNow() }()
			waitFor(t, func() bool { return relay.subscribers.Count() == 1 })
			plugin := openPlugin(ctx, t, address, "h-1")
			waitFor(t, func() bool { return len(relay.connections.Lines()) == 2 && relay.connections.Proving() == 0 })
			if taking.isAsking {
				answered, _ := relay.connections.Ask()
				defer answered()
			}

			givingEnd, takingEnd := fixtures.Passages(t)
			answer := giving(relay.giver(listener), givingEnd)
			if err := taking.take(takingEnd); err != nil {
				t.Fatal(err)
			}
			send(ctx, t, plugin, numbered(2))
			if gave := <-answer; gave.err == nil {
				t.Fatal("the handover counts as done")
			}
			send(ctx, t, plugin, numbered(3))
			if _, err := fixtures.Numbers(ctx, consumer, 2); err != nil {
				t.Fatal(err)
			}
			openPlugin(ctx, t, address, "h-2")
			waitFor(t, func() bool { return relay.sessions.Count() == 2 })
		})
	}
}

func TestARelayFindsTheRunningOneByItsSocketAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay")
	if passage, err := RunningRelay(path); passage != nil || err != nil {
		t.Fatalf("no socket is read as %v, %v", passage, err)
	}
	relay := newRelay(fixtures.Authority(t))
	listener := fixtures.Listener(t)
	defer func() { _ = listener.Close() }()
	former, err := NewRelayListener(path, relay.giver(listener))
	if err != nil {
		t.Fatal(err)
	}
	given := make(chan error, 1)
	go func() {
		_, err := former.Serve(func(error) {})
		given <- err
	}()
	passage, err := RunningRelay(path)
	if passage == nil || err != nil {
		t.Fatalf("the running relay is read as %v, %v", passage, err)
	}
	defer func() { _ = passage.Close() }()
	if _, err := newRelay(fixtures.Authority(t)).taker().Take(passage); err != nil {
		t.Fatal(err)
	}
	if err := <-given; err != nil {
		t.Fatal(err)
	}
	if passage, err := RunningRelay(path); passage != nil || err != nil {
		t.Fatalf("the socket of an ended relay is read as %v, %v", passage, err)
	}
	next, err := NewRelayListener(path, relay.giver(listener))
	if err != nil {
		t.Fatalf("the next relay finds no place for its socket: %v", err)
	}
	_ = next.listener.Close()
}
