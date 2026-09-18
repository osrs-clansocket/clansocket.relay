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
	key, err := base64.RawURLEncoding.DecodeString(body.ConsumerKey)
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
	case grant := <-result:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldGrant: grant}})
	case <-time.After(c.cfg.Wait):
		c.notary.Cancel(id)
		w.WriteHeader(http.StatusGatewayTimeout)
	case <-r.Context().Done():
		c.notary.Cancel(id)
	}
}
