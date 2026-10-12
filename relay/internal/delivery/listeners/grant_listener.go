package listeners

import (
	"encoding/json"
	"net/http"
	"time"

	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
)

type RevokeCounters interface {
	Closed(streams int)
}

type Revokes struct {
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	subscribers *registries.Subscribers
	counters    RevokeCounters
}

func NewRevokes(authority *policies.GrantAuthority, revocations *identitystores.Revocations, subscribers *registries.Subscribers, counters RevokeCounters) *Revokes {
	return &Revokes{authority: authority, revocations: revocations, subscribers: subscribers, counters: counters}
}

func (v *Revokes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readSignedGrantRequest(v.authority, v.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	v.revocations.Revoke(req.grantID, req.grant.ExpiresAt, time.Now())
	closed := v.subscribers.EndGrant(req.clan, req.grantID)
	v.counters.Closed(closed)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
		constants.FieldRevoked: true,
		constants.FieldClosed:  closed,
	}})
}
