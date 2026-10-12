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

type Revokes struct {
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	subscribers *registries.Subscribers
}

func NewRevokes(authority *policies.GrantAuthority, revocations *identitystores.Revocations, subscribers *registries.Subscribers) *Revokes {
	return &Revokes{authority: authority, revocations: revocations, subscribers: subscribers}
}

func (v *Revokes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readSignedGrantRequest(v.authority, v.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	v.revocations.Revoke(req.grantID, req.grant.ExpiresAt, time.Now())
	closed := v.subscribers.EndGrant(req.clan, req.grantID)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
		constants.FieldRevoked: true,
		constants.FieldClosed:  closed,
	}})
}
