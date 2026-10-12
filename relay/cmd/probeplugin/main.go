package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/coder/websocket"

	"clansocket-go-app/internal/ingest/constants"
)

type options struct {
	url      string
	rsn      string
	hash     string
	clan     string
	rank     string
	every    time.Duration
	duration time.Duration
}

func send(ctx context.Context, conn *websocket.Conn, frame map[string]any) error {
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

func drain(ctx context.Context, conn *websocket.Conn) {
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}

func run(o options) error {
	ctx, cancel := context.WithTimeout(context.Background(), o.duration)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, o.url, nil)
	if err != nil {
		return fmt.Errorf("dial %s: %w", o.url, err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	go drain(ctx, conn)

	if err := send(ctx, conn, map[string]any{"type": constants.TypeHello, "protocolVersion": constants.ProtocolVersion}); err != nil {
		return err
	}
	identity := map[string]any{"type": constants.TypeIdentity, "rsn": o.rsn, "accountHash": o.hash, "clanName": o.clan, "clanRank": o.rank, "world": 301}
	login := map[string]any{"type": constants.TypeLoginState, "state": constants.StateLoggedIn}
	if err := send(ctx, conn, map[string]any{"type": constants.TypeBatch, "seq": 1, "tick": 1, "events": []any{identity, login}}); err != nil {
		return err
	}

	ticker := time.NewTicker(o.every)
	defer ticker.Stop()
	for seq := 2; ; seq++ {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			xp := map[string]any{"type": "xp_gained", "skill": "Attack", "xp": seq * 10, "delta": 10}
			if err := send(ctx, conn, map[string]any{"type": constants.TypeBatch, "seq": seq, "tick": seq, "events": []any{xp}}); err != nil {
				return err
			}
		}
	}
}

func main() {
	var o options
	flag.StringVar(&o.url, "url", "ws://127.0.0.1:8787/data", "relay plugin socket")
	flag.StringVar(&o.rsn, "rsn", "ProbeRsn", "RuneScape name the probe reports")
	flag.StringVar(&o.hash, "hash", "probehash", "account hash the probe reports")
	flag.StringVar(&o.clan, "clan", "PrivacyProbeClan", "clan name the probe reports")
	flag.StringVar(&o.rank, "rank", "Owner", "clan rank the probe reports")
	flag.DurationVar(&o.every, "every", 2*time.Second, "interval between batches")
	flag.DurationVar(&o.duration, "for", time.Minute, "how long the probe stays connected")
	flag.Parse()

	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "probeplugin:", err)
		os.Exit(1)
	}
}
