package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
)

type options struct {
	url      string
	rsn      string
	hash     string
	clan     string
	rank     string
	version  string
	approves bool
	stops    time.Duration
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

func answer(ctx context.Context, conn *websocket.Conn, o options) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var frame struct {
			Type      string `json:"type"`
			RequestID int64  `json:"requestId"`
			Name      string `json:"requestingDisplayName"`
		}
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		switch frame.Type {
		case constants.TypePlayerConsentRequest:
			if o.approves {
				fmt.Printf("approving %q\n", frame.Name)
				err = send(ctx, conn, map[string]any{"type": constants.TypePlayerConsentResponse, "requestId": frame.RequestID, "action": constants.ActionConfirm})
				time.AfterFunc(o.stops, func() {
					_ = send(ctx, conn, map[string]any{"type": constants.TypePlayerGrants, constants.FieldGrantIDs: []string{}, constants.FieldAccountHash: o.hash})
				})
			}
		case constants.TypeReidentify:
			err = identify(ctx, conn, o)
		}
		if err != nil {
			return
		}
	}
}

func identify(ctx context.Context, conn *websocket.Conn, o options) error {
	identity := map[string]any{"type": constants.TypeIdentity, "rsn": o.rsn, "accountHash": o.hash, "clanName": o.clan, "clanRank": o.rank, "pluginVersion": o.version, "world": 301}
	login := map[string]any{"type": constants.TypeLoginState, "state": constants.StateLoggedIn}
	stats := map[string]any{"type": "stats", "hash": "synthetic", "skills": map[string]any{"Attack": map[string]int{"level": 1, "xp": 0}}}
	return send(ctx, conn, map[string]any{"type": constants.TypeBatch, "tick": 1, "events": []any{identity, login, stats}})
}

func run(o options) error {
	ctx, cancel := context.WithTimeout(context.Background(), o.duration)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, o.url, nil)
	if err != nil {
		return fmt.Errorf("dial %s: %w", o.url, err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	go answer(ctx, conn, o)

	if err := send(ctx, conn, map[string]any{"type": constants.TypeHello, "protocolVersion": constants.ProtocolVersion}); err != nil {
		return err
	}
	if err := identify(ctx, conn, o); err != nil {
		return err
	}

	ticker := time.NewTicker(o.every)
	defer ticker.Stop()
	for seq := 1; ; seq++ {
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
	flag.StringVar(&o.version, "version", constants.PlayerGrantPluginVersion, "plugin version the probe reports")
	flag.BoolVar(&o.approves, "approve", false, "approve each service that asks for the player's own data")
	flag.DurationVar(&o.stops, "stop", time.Hour, "how long an approval lasts before the player ends it")
	flag.DurationVar(&o.every, "every", 2*time.Second, "interval between batches")
	flag.DurationVar(&o.duration, "for", time.Minute, "how long the probe stays connected")
	flag.Parse()

	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "probeplugin:", err)
		os.Exit(1)
	}
}
