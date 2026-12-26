package endpoints

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"relay/core/types"
	"relay/runtime/coordinators"
	"relay/runtime/registries"
	"relay/runtime/state"
)

func serveVerifies(t *testing.T, v *VerifyRequests) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("POST /v1/clans/{clanId}/verify", v)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestVerifyResolvesOnTheHoldersConfirmation(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := registries.NewSessions()
	sess := pluginSession(sessions, "clan-1")

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: 3 * time.Second}, verifier, sessions, testPrompts()))

	type result struct {
		status      int
		rsn         string
		accountHash string
	}
	done := make(chan result, 1)
	go func() {
		resp, err := http.Post(srv.URL+"/v1/clans/clan-1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
		if err != nil {
			done <- result{}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var out struct {
			Data struct {
				RSN         string `json:"rsn"`
				AccountHash string `json:"accountHash"`
			} `json:"data"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		done <- result{status: resp.StatusCode, rsn: out.Data.RSN, accountHash: out.Data.AccountHash}
	}()

	var request types.Frame
	select {
	case request = <-sess.Out:
	case <-time.After(2 * time.Second):
		t.Fatal("no rsn_verify_request reached the plugin session")
	}

	var payload struct {
		RequestID int64 `json:"requestId"`
	}
	if err := json.Unmarshal(request.Field("requestId"), &payload.RequestID); err != nil {
		t.Fatalf("the verify request payload is not readable: %v", err)
	}
	if !verifier.Complete(payload.RequestID, "clan-1", "Bane", "hash-1") {
		t.Fatal("the verifier refused the rsn holder's confirmation")
	}

	got := <-done
	if got.status != http.StatusOK {
		t.Fatalf("the verify returned %d, want 200", got.status)
	}
	if got.rsn != "Bane" || got.accountHash != "hash-1" {
		t.Fatalf("the verify resolved to (%q, %q), want (Bane, hash-1)", got.rsn, got.accountHash)
	}
}

func TestClanlessVerifyPromptsOnlyThePlayersOwnSocket(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := registries.NewSessions()
	holder := &state.Session{ID: "plugin-holder", Out: make(chan types.Frame, 4)}
	holder.SetAccount("hash-1", "Bane")
	stranger := &state.Session{ID: "plugin-stranger", Out: make(chan types.Frame, 4)}
	stranger.SetAccount("hash-2", "Zezima")
	sessions.Open(holder)
	sessions.Open(stranger)

	mux := http.NewServeMux()
	mux.Handle("POST /v1/verify", NewClanlessVerifyRequests(VerifyConfig{Wait: 3 * time.Second}, verifier, sessions, testPrompts()))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	done := make(chan int, 1)
	go func() {
		resp, err := http.Post(srv.URL+"/v1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
		if err != nil {
			done <- 0
			return
		}
		_ = resp.Body.Close()
		done <- resp.StatusCode
	}()

	var request types.Frame
	select {
	case request = <-holder.Out:
	case <-time.After(2 * time.Second):
		t.Fatal("no rsn_verify_request reached the holder's socket")
	}
	if len(stranger.Out) != 0 {
		t.Fatal("a clanless verify prompted a player with another name")
	}

	var payload struct {
		RequestID int64 `json:"requestId"`
	}
	if err := json.Unmarshal(request.Field("requestId"), &payload.RequestID); err != nil {
		t.Fatalf("the verify request payload is not readable: %v", err)
	}
	if !verifier.Complete(payload.RequestID, "", "Bane", "hash-1") {
		t.Fatal("the verifier refused the clanless holder's confirmation")
	}
	if status := <-done; status != http.StatusOK {
		t.Fatalf("the clanless verify returned %d, want 200", status)
	}
}

func TestVerifyWithNoClanMemberOnlineIsConflict(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := registries.NewSessions()

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: time.Second}, verifier, sessions, testPrompts()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
	if err != nil {
		t.Fatalf("the verify request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("a verify with no clan member online returned %d, want 409", resp.StatusCode)
	}
}

func TestClanlessVerifyRefusesANameLongerThanTheGameAdmitsAheadOfTheLimiter(t *testing.T) {
	mux := http.NewServeMux()
	sessions := registries.NewSessions()
	mux.Handle("POST /v1/verify", NewClanlessVerifyRequests(VerifyConfig{Wait: 50 * time.Millisecond}, coordinators.NewVerifier(), sessions, onePrompt()))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	post := func(name string) int {
		body := `{"requestedRsn":"` + name + `"}`
		resp, err := http.Post(srv.URL+"/v1/verify", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("the verify request failed: %v", err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	long := strings.Repeat("a", 13)
	for range 2 {
		if status := post(long); status != http.StatusBadRequest {
			t.Fatalf("a 13-character name returned %d, want 400", status)
		}
	}
	for range 2 {
		if status := post("Twelve__chars"); status != http.StatusConflict {
			t.Fatalf("a name of 12 characters with no player online returned %d, want 409 ahead of the limiter", status)
		}
	}
	holder := &state.Session{ID: "plugin-holder", Out: make(chan types.Frame, 4)}
	holder.SetAccount("hash-1", "Twelve chars")
	sessions.Open(holder)
	if status := post("Twelve__chars"); status != http.StatusGatewayTimeout {
		t.Fatalf("the first verify that prompts the player returned %d, want 504", status)
	}
	if status := post("Twelve__chars"); status != http.StatusTooManyRequests {
		t.Fatalf("the second verify returned %d, want 429", status)
	}
}

func TestVerifyTimesOutWithoutConfirmation(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := registries.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: 100 * time.Millisecond}, verifier, sessions, testPrompts()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
	if err != nil {
		t.Fatalf("the verify request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("a verify with no confirmation returned %d, want 504", resp.StatusCode)
	}
}
