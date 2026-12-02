package listeners

import (
	"encoding/json"
	"net/http"
	"time"

	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/guards"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
)

const accountLimitPrefix = "account:"

type DataRequestConfig struct {
	Wait time.Duration
}

type DataRequests struct {
	cfg         DataRequestConfig
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	sessions    *ingeststores.Sessions
	registry    *registries.DataRequests
	limiter     *throttling.KeyedLimiter
}

func NewDataRequests(cfg DataRequestConfig, authority *policies.GrantAuthority, revocations *identitystores.Revocations, sessions *ingeststores.Sessions, registry *registries.DataRequests, limiter *throttling.KeyedLimiter) *DataRequests {
	return &DataRequests{cfg: cfg, authority: authority, revocations: revocations, sessions: sessions, registry: registry, limiter: limiter}
}

type dataRequestBody struct {
	AccountHash    string   `json:"accountHash"`
	RequestingName string   `json:"requestingName"`
	Requester      string   `json:"requester"`
	Switches       []string `json:"switches"`
	Mode           string   `json:"mode"`
	Seconds        int      `json:"seconds"`
}

func (b dataRequestBody) valid() bool {
	if b.AccountHash == "" || len(b.Switches) == 0 {
		return false
	}
	if b.Mode != constants.ModeSnapshot && b.Mode != constants.ModeWindow {
		return false
	}
	if b.Seconds < constants.DataRequestSecondsMin || b.Seconds > constants.DataRequestSecondsMax {
		return false
	}
	seen := make(map[string]bool, len(b.Switches))
	for _, s := range b.Switches {
		if seen[s] || !constants.IsStreamSwitch(s) {
			return false
		}
		seen[s] = true
	}
	return true
}

func (d *DataRequests) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readSignedGrantRequest(d.authority, d.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	var body dataRequestBody
	if json.Unmarshal(req.body, &body) != nil || !body.valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := time.Now()
	if !d.limiter.Allow(req.clan, now) || !d.limiter.Allow(accountLimitPrefix+body.AccountHash, now) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	versions := d.sessions.AccountVersions(req.clan, body.AccountHash)
	if len(versions) == 0 {
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}
	if !anyVersionAtLeast(versions, constants.DataRequestPluginVersion) {
		w.WriteHeader(http.StatusUpgradeRequired)
		return
	}

	id, decided, done, open := d.registry.Open(registries.DataRequestOpening{
		ClanID:      req.clan,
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
	if d.sessions.DeliverToAccount(req.clan, body.AccountHash, factories.DataRequest(id, ask)) == 0 {
		d.registry.Close(id)
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}

	if !d.awaitConsent(w, r, req.clan, body.AccountHash, id, decided) {
		return
	}

	window := time.NewTimer(time.Duration(body.Seconds) * time.Second)
	defer window.Stop()
	select {
	case <-done:
	case <-window.C:
	case <-r.Context().Done():
		d.end(req.clan, body.AccountHash, id)
		return
	}

	answer := d.end(req.clan, body.AccountHash, id)
	if answer.Gone && len(answer.Items) == 0 {
		refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{constants.FieldData: answer})
}

func (d *DataRequests) awaitConsent(w http.ResponseWriter, r *http.Request, clan, accountHash string, id int64, decided <-chan registries.Decision) bool {
	select {
	case decision := <-decided:
		switch decision {
		case registries.DecisionConfirmed:
			return true
		case registries.DecisionGone:
			d.end(clan, accountHash, id)
			refuse(w, http.StatusConflict, constants.ReasonNotConnected)
		default:
			d.end(clan, accountHash, id)
			refuse(w, http.StatusForbidden, constants.ReasonDeclined)
		}
	case <-time.After(d.cfg.Wait):
		d.end(clan, accountHash, id)
		refuse(w, http.StatusForbidden, constants.ReasonDeclined)
	case <-r.Context().Done():
		d.end(clan, accountHash, id)
	}
	return false
}

func (d *DataRequests) end(clan, accountHash string, id int64) registries.DataAnswer {
	answer := d.registry.Close(id)
	d.sessions.DeliverToAccount(clan, accountHash, factories.DataRequestCancelled(id))
	return answer
}

func anyVersionAtLeast(versions []string, minimum string) bool {
	for _, v := range versions {
		if guards.VersionAtLeast(v, minimum) {
			return true
		}
	}
	return false
}

func refuse(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{constants.FieldReason: reason})
}
