package listeners

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/identity/coordinators"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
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
	sessions := ingeststores.NewSessions()
	sess := pluginSession(sessions, "clan-1")

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: 3 * time.Second}, verifier, sessions, testLimiter()))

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
	if err := json.Unmarshal(request.Payload, &payload); err != nil {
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

func TestVerifyWithNoClanMemberOnlineIsConflict(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := ingeststores.NewSessions()

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: time.Second}, verifier, sessions, testLimiter()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
	if err != nil {
		t.Fatalf("the verify request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("a verify with no clan member online returned %d, want 409", resp.StatusCode)
	}
}

func TestVerifyTimesOutWithoutConfirmation(t *testing.T) {
	verifier := coordinators.NewVerifier()
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveVerifies(t, NewVerifyRequests(VerifyConfig{Wait: 100 * time.Millisecond}, verifier, sessions, testLimiter()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/verify", "application/json", strings.NewReader(`{"requestedRsn":"Bane"}`))
	if err != nil {
		t.Fatalf("the verify request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("a verify with no confirmation returned %d, want 504", resp.StatusCode)
	}
}
