package listeners

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/identity/coordinators"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

func testLimiter() *throttling.KeyedLimiter {
	return throttling.NewKeyedLimiter(100, 100, time.Minute)
}

func serveClaims(t *testing.T, c *ClaimRequests) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("POST /v1/clans/{clanId}/claim", c)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func claimBody(t *testing.T, key ed25519.PublicKey) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"consumerKey":    base64.RawURLEncoding.EncodeToString(key),
		"requestingName": "OSRS Clans",
	})
	if err != nil {
		t.Fatalf("could not marshal the claim body: %v", err)
	}
	return string(body)
}

func TestClaimMintsAGrantOnOwnerConsent(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	notary := coordinators.NewNotary(authority, time.Hour)
	sessions := ingeststores.NewSessions()
	sess := pluginSession(sessions, "clan-1")

	srv := serveClaims(t, NewClaimRequests(ClaimConfig{Wait: 3 * time.Second}, notary, sessions, testLimiter()))

	type answer struct {
		Grant       string `json:"grant"`
		ConfirmedBy struct {
			RSN      string `json:"rsn"`
			ClanRank string `json:"clanRank"`
		} `json:"confirmedBy"`
		ClanProof json.RawMessage `json:"clanProof"`
	}
	type result struct {
		status int
		answer answer
	}
	done := make(chan result, 1)
	go func() {
		resp, err := http.Post(srv.URL+"/v1/clans/clan-1/claim", "application/json", strings.NewReader(claimBody(t, consumerKey)))
		if err != nil {
			done <- result{}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var out struct {
			Data answer `json:"data"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		done <- result{status: resp.StatusCode, answer: out.Data}
	}()

	var request types.Frame
	select {
	case request = <-sess.Out:
	case <-time.After(2 * time.Second):
		t.Fatal("no claim_consent_request reached the plugin session")
	}

	var payload struct {
		RequestID int64 `json:"requestId"`
	}
	if err := json.Unmarshal(request.Field("requestId"), &payload.RequestID); err != nil {
		t.Fatalf("the claim request payload is not readable: %v", err)
	}
	confirmer := types.Confirmer{RSN: "Bane", ClanRank: "Owner", ClanProof: json.RawMessage(`{"roster":["Bane"]}`)}
	if !notary.Complete(payload.RequestID, "clan-1", confirmer, time.Now()) {
		t.Fatal("the notary refused a valid owner consent")
	}

	got := <-done
	if got.status != http.StatusOK {
		t.Fatalf("the claim returned %d, want 200", got.status)
	}
	grant, ok := authority.Verify(got.answer.Grant, time.Now())
	if !ok || grant.ClanName != "clan-1" || string(grant.ConsumerKey) != string(consumerKey) {
		t.Fatalf("the returned grant did not match the claim: %+v", grant)
	}
	if got.answer.ConfirmedBy.RSN != "Bane" || got.answer.ConfirmedBy.ClanRank != "Owner" || string(got.answer.ClanProof) != `{"roster":["Bane"]}` {
		t.Fatalf("the claim answer did not name its confirmer and roster: %+v", got.answer)
	}
}

func TestClaimWithNoClanMemberOnlineIsConflict(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	notary := coordinators.NewNotary(authority, time.Hour)
	sessions := ingeststores.NewSessions()

	srv := serveClaims(t, NewClaimRequests(ClaimConfig{Wait: time.Second}, notary, sessions, testLimiter()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/claim", "application/json", strings.NewReader(claimBody(t, consumerKey)))
	if err != nil {
		t.Fatalf("the claim request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("a claim with no clan member online returned %d, want 409", resp.StatusCode)
	}
}

func TestClaimIsRateLimited(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	notary := coordinators.NewNotary(authority, time.Hour)
	sessions := ingeststores.NewSessions()
	limiter := throttling.NewKeyedLimiter(1, 0, time.Minute)

	srv := serveClaims(t, NewClaimRequests(ClaimConfig{Wait: time.Second}, notary, sessions, limiter))

	first, err := http.Post(srv.URL+"/v1/clans/clan-1/claim", "application/json", strings.NewReader(claimBody(t, consumerKey)))
	if err != nil {
		t.Fatalf("the first claim failed: %v", err)
	}
	_ = first.Body.Close()
	if first.StatusCode == http.StatusTooManyRequests {
		t.Fatal("the first claim was rate limited before the cap")
	}

	second, err := http.Post(srv.URL+"/v1/clans/clan-1/claim", "application/json", strings.NewReader(claimBody(t, consumerKey)))
	if err != nil {
		t.Fatalf("the second claim failed: %v", err)
	}
	_ = second.Body.Close()
	if second.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("the second claim returned %d, want 429", second.StatusCode)
	}
}

func TestClaimTimesOutWithoutConsent(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	notary := coordinators.NewNotary(authority, time.Hour)
	sessions := ingeststores.NewSessions()
	pluginSession(sessions, "clan-1")

	srv := serveClaims(t, NewClaimRequests(ClaimConfig{Wait: 100 * time.Millisecond}, notary, sessions, testLimiter()))

	resp, err := http.Post(srv.URL+"/v1/clans/clan-1/claim", "application/json", strings.NewReader(claimBody(t, consumerKey)))
	if err != nil {
		t.Fatalf("the claim request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("a claim with no consent returned %d, want 504", resp.StatusCode)
	}
}
