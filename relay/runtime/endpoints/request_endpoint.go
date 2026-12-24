package endpoints

import (
	"encoding/json"
	"net/http"
	"time"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/policies"
	"relay/core/predicates"
	"relay/core/validators"
	"relay/runtime/coordinators"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

const accountLimitPrefix = "account:"

type DataRequestConfig struct {
	Wait time.Duration
}

type DataRequests struct {
	cfg         DataRequestConfig
	authority   *policies.GrantAuthority
	revocations *state.Revocations
	sessions    *registries.Sessions
	registry    *registries.DataRequests
	limiter     *throttling.KeyedLimiter
}

func NewDataRequests(cfg DataRequestConfig, authority *policies.GrantAuthority, revocations *state.Revocations, sessions *registries.Sessions, registry *registries.DataRequests, limiter *throttling.KeyedLimiter) *DataRequests {
	return &DataRequests{cfg: cfg, authority: authority, revocations: revocations, sessions: sessions, registry: registry, limiter: limiter}
}

func (d *DataRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readers.ReadSignedGrantRequest(d.authority, d.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	var body validators.DataRequestBody
	if json.Unmarshal(req.Body, &body) != nil || !body.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := time.Now()
	if !d.limiter.Allow(req.Clan, now) || !d.limiter.Allow(accountLimitPrefix+body.AccountHash, now) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	versions := d.sessions.AccountVersions(req.Clan, body.AccountHash)
	if len(versions) == 0 {
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}
	if !predicates.AnyVersionAtLeast(versions, constants.DataRequestPluginVersion) {
		w.WriteHeader(http.StatusUpgradeRequired)
		return
	}

	id, decided, done, open := d.registry.Open(registries.DataRequestOpening{
		ClanID:      req.Clan,
		AccountHash: body.AccountHash,
		Switches:    body.Switches,
		Snapshot:    body.Mode == constants.ModeSnapshot,
	})
	if !open {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	ask := factories.DataRequestAsk{
		RequestingName: body.RequestingName,
		Requester:      body.Requester,
		Switches:       body.Switches,
		Mode:           body.Mode,
		Seconds:        body.Seconds,
		ExpiresAt:      now.Add(d.cfg.Wait).UnixMilli(),
	}
	if d.sessions.DeliverToAccount(req.Clan, body.AccountHash, factories.DataRequest(id, ask)) == 0 {
		d.registry.Close(id)
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}

	if !d.awaitConsent(w, r, req.Clan, body.AccountHash, id, decided) {
		return
	}

	window := time.NewTimer(time.Duration(body.Seconds) * time.Second)
	defer window.Stop()
	select {
	case <-done:
	case <-window.C:
	case <-r.Context().Done():
		d.end(req.Clan, body.AccountHash, id)
		return
	}

	answer := d.end(req.Clan, body.AccountHash, id)
	if answer.Gone && len(answer.Items) == 0 {
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{constants.FieldData: answer})
}

func (d *DataRequests) awaitConsent(w http.ResponseWriter, r *http.Request, clan, accountHash string, id int64, decided <-chan registries.Decision) bool {
	decision, outcome := coordinators.Await(r.Context(), decided, d.cfg.Wait, func() { d.end(clan, accountHash, id) })
	switch {
	case outcome == coordinators.TimedOut:
		refuse(w, http.StatusForbidden, constants.ReasonDeclined)
	case outcome == coordinators.Gone:
	case decision == registries.DecisionConfirmed:
		return true
	case decision == registries.DecisionGone:
		d.end(clan, accountHash, id)
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
	default:
		d.end(clan, accountHash, id)
		refuse(w, http.StatusForbidden, constants.ReasonDeclined)
	}
	return false
}

func (d *DataRequests) end(clan, accountHash string, id int64) registries.DataAnswer {
	answer := d.registry.Close(id)
	d.sessions.DeliverToAccount(clan, accountHash, factories.DataRequestCancelled(id))
	return answer
}

func refuse(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{constants.FieldReason: reason})
}
