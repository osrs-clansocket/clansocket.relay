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
	clanless bool
	verifier *coordinators.Verifier
	sessions *ingeststores.Sessions
	limiter  *throttling.KeyedLimiter
}

func NewVerifyRequests(cfg VerifyConfig, verifier *coordinators.Verifier, sessions *ingeststores.Sessions, limiter *throttling.KeyedLimiter) *VerifyRequests {
	return &VerifyRequests{cfg: cfg, verifier: verifier, sessions: sessions, limiter: limiter}
}

func NewClanlessVerifyRequests(cfg VerifyConfig, verifier *coordinators.Verifier, sessions *ingeststores.Sessions, limiter *throttling.KeyedLimiter) *VerifyRequests {
	return &VerifyRequests{cfg: cfg, clanless: true, verifier: verifier, sessions: sessions, limiter: limiter}
}

const clanlessLimitPrefix = "rsn:"

func (v *VerifyRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RequestedRSN   string `json:"requestedRsn"`
		RequestingName string `json:"requestingName"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || types.FoldRSN(body.RequestedRSN) == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	clan := types.FoldClan(r.PathValue("clanId"))
	if !v.clanless && clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	limitKey := clan
	if v.clanless {
		clan = ""
		limitKey = clanlessLimitPrefix + types.FoldRSN(body.RequestedRSN)
	}
	if !v.limiter.Allow(limitKey, time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	id, result := v.open(clan, body.RequestedRSN)
	expiresAt := time.Now().Add(v.cfg.Wait).UnixMilli()
	if v.deliver(clan, body.RequestedRSN, factories.RSNVerifyRequest(id, body.RequestingName, body.RequestedRSN, expiresAt)) == 0 {
		v.verifier.Cancel(id)
		w.WriteHeader(http.StatusConflict)
		return
	}

	select {
	case res := <-result:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldRSN: res.RSN, constants.FieldAccountHash: res.AccountHash}})
	case <-time.After(v.cfg.Wait):
		v.withdraw(clan, body.RequestedRSN, id)
		w.WriteHeader(http.StatusGatewayTimeout)
	case <-r.Context().Done():
		v.withdraw(clan, body.RequestedRSN, id)
	}
}

func (v *VerifyRequests) withdraw(clan, requestedRSN string, id int64) {
	v.verifier.Cancel(id)
	v.deliver(clan, requestedRSN, factories.RSNVerifyCancelled(id))
}

func (v *VerifyRequests) open(clan, requestedRSN string) (int64, <-chan coordinators.VerifyResult) {
	if clan == "" {
		return v.verifier.OpenAnyClan(requestedRSN)
	}
	return v.verifier.Open(clan, requestedRSN)
}

func (v *VerifyRequests) deliver(clan, requestedRSN string, f types.Frame) int {
	if clan == "" {
		return v.sessions.DeliverToRSN(requestedRSN, f)
	}
	return v.sessions.Deliver(clan, f)
}
