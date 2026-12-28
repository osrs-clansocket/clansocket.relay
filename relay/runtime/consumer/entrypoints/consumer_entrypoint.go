package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
)

const (
	claimWait   = 90 * time.Second
	redialPause = 2 * time.Second
	readLimit   = 4 << 20
)

type service struct {
	base    string
	name    string
	rsn     string
	private ed25519.PrivateKey
	grant   string
	account string
}

func (s *service) claim(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, claimWait)
	defer cancel()
	public := base64.RawURLEncoding.EncodeToString(s.private.Public().(ed25519.PublicKey))
	body, err := json.Marshal(map[string]string{"consumerKey": public, "requestingName": s.name, "requestedRsn": s.rsn})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/v1/players/claim", bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the claim was answered with %s", resp.Status)
	}
	var answer struct {
		Data struct {
			Grant       string `json:"grant"`
			AccountHash string `json:"accountHash"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
		return err
	}
	s.grant, s.account = answer.Data.Grant, answer.Data.AccountHash
	return nil
}

func read(ctx context.Context, conn *websocket.Conn) (map[string]any, error) {
	_, data, err := conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	var frame map[string]any
	return frame, json.Unmarshal(data, &frame)
}

func write(ctx context.Context, conn *websocket.Conn, frame map[string]any) error {
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

func (s *service) stream(ctx context.Context) error {
	url := "ws" + strings.TrimPrefix(s.base, "http") + "/v1/players/" + s.account + "/stream"
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(readLimit)

	if err := write(ctx, conn, map[string]any{constants.FieldType: constants.TypeAuth, constants.FieldGrant: s.grant}); err != nil {
		return err
	}
	challenge, err := read(ctx, conn)
	if err != nil {
		return err
	}
	nonce, _ := challenge[constants.FieldNonce].(string)
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(s.private, []byte(nonce)))
	if err := write(ctx, conn, map[string]any{constants.FieldType: constants.TypeProof, "signature": signature}); err != nil {
		return err
	}
	for {
		frame, err := read(ctx, conn)
		if err != nil {
			return err
		}
		if frame[constants.FieldType] != constants.TypeEvent {
			fmt.Printf("%s %v\n", time.Now().Format(time.TimeOnly), frame[constants.FieldType])
			continue
		}
		body, _ := json.Marshal(frame[constants.FieldData])
		fmt.Printf("%s %v %s\n", time.Now().Format(time.TimeOnly), frame[constants.FieldEvent], body)
	}
}

func (s *service) run(ctx context.Context) error {
	fmt.Printf("asking %q, who answers in the side panel\n", s.rsn)
	if err := s.claim(ctx); err != nil {
		return err
	}
	fmt.Printf("approved by account %s\n", s.account)
	for {
		err := s.stream(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if websocket.CloseStatus(err) == websocket.StatusPolicyViolation {
			return errors.New("the relay refuses the grant")
		}
		fmt.Printf("the stream ended: %v\n", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(redialPause):
		}
	}
}

func main() {
	s := &service{}
	flag.StringVar(&s.base, "url", "http://127.0.0.1:18787", "address of the relay")
	flag.StringVar(&s.name, "name", "Trial service", "name the player sees")
	flag.StringVar(&s.rsn, "rsn", "", "name of the player to ask")
	flag.Parse()

	_, private, err := ed25519.GenerateKey(nil)
	if err == nil {
		s.private = private
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		err = s.run(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "consumer:", err)
		os.Exit(1)
	}
}
