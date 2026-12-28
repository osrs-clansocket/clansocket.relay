package endpoints

import (
	"net/http"
	"time"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/predicates"
	"relay/core/rules"
	"relay/runtime/coordinators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/throttling"
)

type PlayerClaims struct {
	cfg      ClaimConfig
	notary   *coordinators.Notary
	sessions *registries.Sessions
	limiter  *throttling.PromptLimiter
}

func NewPlayerClaims(cfg ClaimConfig, notary *coordinators.Notary, sessions *registries.Sessions, limiter *throttling.PromptLimiter) *PlayerClaims {
	return &PlayerClaims{cfg: cfg, notary: notary, sessions: sessions, limiter: limiter}
}

func (p *PlayerClaims) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ask, key, ok := readClaim(r)
	if !ok || !rules.IsRSN(ask.RequestedRsn) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	versions := p.sessions.RSNVersions(ask.RequestedRsn)
	if len(versions) == 0 {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if !predicates.AnyVersionAtLeast(versions, constants.PlayerGrantPluginVersion) {
		w.WriteHeader(http.StatusUpgradeRequired)
		return
	}
	if !p.limiter.Allow(readers.ClientIP(r, p.cfg.TrustForwarded), rsnLimitPrefix+rules.FoldRSN(ask.RequestedRsn), time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	id, result := p.notary.OpenPlayer(ask.RequestedRsn, ask.RequestingName, key)
	expiresAt := time.Now().Add(p.cfg.Wait).UnixMilli()
	if p.sessions.DeliverToRSN(ask.RequestedRsn, factories.PlayerConsentRequest(id, ask.RequestingName, ask.RequestedRsn, expiresAt)) == 0 {
		p.notary.Cancel(id)
		w.WriteHeader(http.StatusConflict)
		return
	}

	claimed, outcome := coordinators.Await(r.Context(), result, p.cfg.Wait, func() { p.withdraw(ask.RequestedRsn, id) })
	answerClaim(w, outcome, factories.PlayerClaimAnswer(claimed.Grant, claimed.Confirmer))
}

func (p *PlayerClaims) withdraw(requestedRSN string, id int64) {
	p.notary.Cancel(id)
	p.sessions.DeliverToRSN(requestedRSN, factories.PlayerConsentCancelled(id))
}
