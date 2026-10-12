package listeners

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"clansocket-go-app/internal/identity/coordinators"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

type ClaimConfig struct {
	Wait time.Duration
}

type ClaimRequests struct {
	cfg      ClaimConfig
	notary   *coordinators.Notary
	sessions *ingeststores.Sessions
	limiter  *throttling.KeyedLimiter
}

func NewClaimRequests(cfg ClaimConfig, notary *coordinators.Notary, sessions *ingeststores.Sessions, limiter *throttling.KeyedLimiter) *ClaimRequests {
	return &ClaimRequests{cfg: cfg, notary: notary, sessions: sessions, limiter: limiter}
}

func (c *ClaimRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clan := types.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !c.limiter.Allow(clan, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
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

	id, result := c.notary.Open(clan, ed25519.PublicKey(key))
	expiresAt := time.Now().Add(c.cfg.Wait).UnixMilli()
	if c.sessions.Deliver(clan, factories.ClaimConsentRequest(id, body.RequestingName, body.RequestedRsn, clan, expiresAt)) == 0 {
		c.notary.Cancel(id)
		w.WriteHeader(http.StatusConflict)
		return
	}

	select {
	case claimed := <-result:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": claimAnswer(claimed)})
	case <-time.After(c.cfg.Wait):
		c.withdraw(clan, id)
		w.WriteHeader(http.StatusGatewayTimeout)
	case <-r.Context().Done():
		c.withdraw(clan, id)
	}
}

func (c *ClaimRequests) withdraw(clan string, id int64) {
	c.notary.Cancel(id)
	c.sessions.Deliver(clan, factories.ClaimConsentCancelled(id))
}

func claimAnswer(claimed coordinators.ClaimResult) map[string]any {
	proof := claimed.Confirmer.ClanProof
	if len(proof) == 0 {
		proof = json.RawMessage("null")
	}
	return map[string]any{
		constants.FieldGrant: claimed.Grant,
		constants.FieldConfirmedBy: map[string]any{
			constants.FieldRSN:      claimed.Confirmer.RSN,
			constants.FieldClanRank: claimed.Confirmer.ClanRank,
		},
		constants.FieldClanProof: proof,
	}
}
