package listeners

import (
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

type VerifyConfig struct {
	Wait time.Duration
}

type VerifyRequests struct {
	cfg      VerifyConfig
	verifier *coordinators.Verifier
	sessions *ingeststores.Sessions
	limiter  *throttling.KeyedLimiter
}

func NewVerifyRequests(cfg VerifyConfig, verifier *coordinators.Verifier, sessions *ingeststores.Sessions, limiter *throttling.KeyedLimiter) *VerifyRequests {
	return &VerifyRequests{cfg: cfg, verifier: verifier, sessions: sessions, limiter: limiter}
}

func (v *VerifyRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clan := types.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !v.limiter.Allow(clan, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	var body struct {
		RequestedRSN   string `json:"requestedRsn"`
		RequestingName string `json:"requestingName"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.RequestedRSN == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	id, result := v.verifier.Open(clan, body.RequestedRSN)
	expiresAt := time.Now().Add(v.cfg.Wait).UnixMilli()
	if v.sessions.Deliver(clan, factories.RSNVerifyRequest(id, body.RequestingName, body.RequestedRSN, expiresAt)) == 0 {
		v.verifier.Cancel(id)
		w.WriteHeader(http.StatusConflict)
		return
	}

	select {
	case res := <-result:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldRSN: res.RSN, constants.FieldAccountHash: res.AccountHash}})
	case <-time.After(v.cfg.Wait):
		v.verifier.Cancel(id)
		w.WriteHeader(http.StatusGatewayTimeout)
	case <-r.Context().Done():
		v.verifier.Cancel(id)
	}
}
