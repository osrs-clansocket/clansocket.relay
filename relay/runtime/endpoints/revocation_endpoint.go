package endpoints

import (
	"encoding/json"
	"net/http"
	"time"

	"relay/core/constants"
	"relay/core/policies"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/state"
)

type RevokeCounters interface {
	Closed(streams int)
}

type Revokes struct {
	authority   *policies.GrantAuthority
	revocations *state.Revocations
	subscribers *registries.Subscribers
	counters    RevokeCounters
}

func NewRevokes(authority *policies.GrantAuthority, revocations *state.Revocations, subscribers *registries.Subscribers, counters RevokeCounters) *Revokes {
	return &Revokes{authority: authority, revocations: revocations, subscribers: subscribers, counters: counters}
}

func (v *Revokes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readers.ReadSignedGrantRequest(v.authority, v.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	v.revocations.Revoke(req.GrantID, req.Grant.ExpiresAt, time.Now())
	closed := v.subscribers.EndGrant(req.Clan, req.GrantID)
	v.counters.Closed(closed)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
		constants.FieldRevoked: true,
		constants.FieldClosed:  closed,
	}})
}
