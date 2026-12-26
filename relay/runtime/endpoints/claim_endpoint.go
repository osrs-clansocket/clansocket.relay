package endpoints

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"relay/core/factories"
	"relay/core/rules"
	"relay/runtime/coordinators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/throttling"
)

type ClaimConfig struct {
	Wait           time.Duration
	TrustForwarded bool
}

type ClaimRequests struct {
	cfg      ClaimConfig
	notary   *coordinators.Notary
	sessions *registries.Sessions
	limiter  *throttling.PromptLimiter
}

func NewClaimRequests(cfg ClaimConfig, notary *coordinators.Notary, sessions *registries.Sessions, limiter *throttling.PromptLimiter) *ClaimRequests {
	return &ClaimRequests{cfg: cfg, notary: notary, sessions: sessions, limiter: limiter}
}

func (c *ClaimRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clan := rules.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var body struct {
		ConsumerKey    string `json:"consumerKey"`
		RequestingName string `json:"requestingName"`
		RequestedRsn   string `json:"requestedRsn"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	key, err := base64.RawURLEncoding.Strict().DecodeString(body.ConsumerKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !c.sessions.HoldsClan(clan) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if !c.limiter.Allow(readers.ClientIP(r, c.cfg.TrustForwarded), clan, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	id, result := c.notary.Open(clan, ed25519.PublicKey(key))
	expiresAt := time.Now().Add(c.cfg.Wait).UnixMilli()
	if c.sessions.Deliver(clan, factories.ClaimConsentRequest(id, body.RequestingName, body.RequestedRsn, clan, expiresAt)) == 0 {
		c.notary.Cancel(id)
		w.WriteHeader(http.StatusConflict)
		return
	}

	claimed, outcome := coordinators.Await(r.Context(), result, c.cfg.Wait, func() { c.withdraw(clan, id) })
	switch outcome {
	case coordinators.Answered:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": factories.ClaimAnswer(claimed.Grant, claimed.Confirmer)})
	case coordinators.TimedOut:
		w.WriteHeader(http.StatusGatewayTimeout)
	case coordinators.Gone:
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func (c *ClaimRequests) withdraw(clan string, id int64) {
	c.notary.Cancel(id)
	c.sessions.Deliver(clan, factories.ClaimConsentCancelled(id))
}
