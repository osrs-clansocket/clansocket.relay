package readers

import (
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"time"

	"relay/core/constants"
	"relay/core/policies"
	"relay/core/rules"
	"relay/runtime/state"
)

type SignedGrantRequest struct {
	Key     string
	GrantID string
	Grant   policies.Grant
	Body    []byte
}

func AudienceKey(r *http.Request) string {
	if account := r.PathValue("accountHash"); account != "" {
		return rules.PlayerKey(account)
	}
	return rules.FoldClan(r.PathValue("clanId"))
}

func AdmitGrant(authority *policies.GrantAuthority, revocations *state.Revocations, token, key string, now time.Time) (policies.Grant, string, bool) {
	grantID := policies.GrantID(token)
	grant, ok := authority.Verify(token, now)
	if !ok || grant.ClanName != key || revocations.Revoked(grantID, now) {
		return policies.Grant{}, "", false
	}
	return grant, grantID, true
}

func ReadSignedGrantRequest(authority *policies.GrantAuthority, revocations *state.Revocations, r *http.Request) (SignedGrantRequest, int) {
	key := AudienceKey(r)
	if key == "" {
		return SignedGrantRequest{}, http.StatusBadRequest
	}

	now := time.Now()
	grant, grantID, ok := AdmitGrant(authority, revocations, r.Header.Get(constants.HeaderGrant), key, now)
	if !ok {
		return SignedGrantRequest{}, http.StatusUnauthorized
	}

	timestamp, err := strconv.ParseInt(r.Header.Get(constants.HeaderTimestamp), 10, 64)
	if err != nil || !policies.WithinSkew(timestamp, now) {
		return SignedGrantRequest{}, http.StatusUnauthorized
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, policies.CommandBodyCap))
	if err != nil {
		return SignedGrantRequest{}, http.StatusBadRequest
	}

	sig, err := base64.RawURLEncoding.Strict().DecodeString(r.Header.Get(constants.HeaderSignature))
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, policies.SignedRequest(timestamp, body), sig) {
		return SignedGrantRequest{}, http.StatusUnauthorized
	}
	return SignedGrantRequest{Key: key, GrantID: grantID, Grant: grant, Body: body}, http.StatusOK
}
