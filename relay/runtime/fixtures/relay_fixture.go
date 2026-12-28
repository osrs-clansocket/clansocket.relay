package fixtures

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"testing"

	"github.com/coder/websocket"

	"relay/runtime/adapters"
)

func Listener(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func Passages(t *testing.T) (*adapters.Passage, *adapters.Passage) {
	t.Helper()
	address := &net.UnixAddr{Name: filepath.Join(t.TempDir(), "relay"), Net: "unixpacket"}
	listener, err := net.ListenUnix(address.Net, address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	taking, err := net.DialUnix(address.Net, nil, address)
	if err != nil {
		t.Fatal(err)
	}
	giving, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	former, next := adapters.NewPassage(giving), adapters.NewPassage(taking)
	t.Cleanup(func() {
		_ = former.Close()
		_ = next.Close()
	})
	return former, next
}

func Numbers(ctx context.Context, conn *websocket.Conn, wanted int) (map[string]int, error) {
	last := make(map[string]int)
	for read := 0; read < wanted; {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return last, fmt.Errorf("after %d events: %w", read, err)
		}
		account, number, ok := numberOf(data)
		if !ok {
			continue
		}
		if before := max(last[account], 1); number != before+1 {
			return last, fmt.Errorf("%s: event %d follows %d", account, number, before)
		}
		last[account] = number
		read++
	}
	return last, nil
}

func numberOf(data []byte) (string, int, bool) {
	var frame struct {
		Event   string `json:"event"`
		Account string `json:"accountHash"`
		Data    struct {
			Number int `json:"number"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Event != "xp_gained" {
		return "", 0, false
	}
	return frame.Account, frame.Data.Number, true
}
