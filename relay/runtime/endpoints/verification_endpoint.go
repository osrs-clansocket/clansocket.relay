package endpoints

import (
	"encoding/json"
	"net/http"
	"time"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/coordinators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/throttling"
)

type VerifyConfig struct {
	Wait           time.Duration
	TrustForwarded bool
}

type VerifyRequests struct {
	cfg      VerifyConfig
	clanless bool
	verifier *coordinators.Verifier
	sessions *registries.Sessions
	limiter  *throttling.PromptLimiter
}

func NewVerifyRequests(cfg VerifyConfig, verifier *coordinators.Verifier, sessions *registries.Sessions, limiter *throttling.PromptLimiter) *VerifyRequests {
	return &VerifyRequests{cfg: cfg, verifier: verifier, sessions: sessions, limiter: limiter}
}

func NewClanlessVerifyRequests(cfg VerifyConfig, verifier *coordinators.Verifier, sessions *registries.Sessions, limiter *throttling.PromptLimiter) *VerifyRequests {
	return &VerifyRequests{cfg: cfg, clanless: true, verifier: verifier, sessions: sessions, limiter: limiter}
}

const clanlessLimitPrefix = "rsn:"

func (v *VerifyRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RequestedRSN   string `json:"requestedRsn"`
		RequestingName string `json:"requestingName"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || !rules.IsRSN(body.RequestedRSN) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	clan := rules.FoldClan(r.PathValue("clanId"))
	if !v.clanless && clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	limitKey := clan
	isOnline := v.sessions.HoldsClan(clan)
	if v.clanless {
		clan = ""
		limitKey = clanlessLimitPrefix + rules.FoldRSN(body.RequestedRSN)
		isOnline = v.sessions.HoldsRSN(body.RequestedRSN)
	}
	if !isOnline {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if !v.limiter.Allow(readers.ClientIP(r, v.cfg.TrustForwarded), limitKey, time.Now()) {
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

	res, outcome := coordinators.Await(r.Context(), result, v.cfg.Wait, func() { v.withdraw(clan, body.RequestedRSN, id) })
	switch outcome {
	case coordinators.Answered:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldRSN: res.RSN, constants.FieldAccountHash: res.AccountHash}})
	case coordinators.TimedOut:
		w.WriteHeader(http.StatusGatewayTimeout)
	case coordinators.Gone:
	default:
		w.WriteHeader(http.StatusInternalServerError)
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
