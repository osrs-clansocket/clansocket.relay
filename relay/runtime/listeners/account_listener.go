package listeners

import (
	"encoding/json"
	"slices"
	"time"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

func (l *SocketListener) handlePlayerResponse(sess *state.Session, data []byte, now time.Time) {
	if l.claims == nil || !sess.Authenticated() {
		return
	}
	var in struct {
		RequestID int64  `json:"requestId"`
		Action    string `json:"action"`
	}
	if json.Unmarshal(data, &in) != nil || in.Action != constants.ActionConfirm {
		return
	}
	if len(sess.Grants()) >= constants.PlayerGrantsMax {
		l.send(sess, factories.Error(constants.ReasonGrantListTooLarge))
		return
	}
	granted, ok := l.claims.CompletePlayer(in.RequestID, types.Confirmer{
		RSN:         sess.Identity.RSN,
		AccountHash: sess.Identity.AccountHash,
	}, now)
	if !ok {
		return
	}
	sess.AllowGrant(granted.ID)
	l.send(sess, factories.PlayerGrant(granted))
}

func (l *SocketListener) handlePlayerGrants(sess *state.Session, data []byte) {
	var in struct {
		GrantIDs    []string `json:"grantIds"`
		AccountHash string   `json:"accountHash"`
	}
	if json.Unmarshal(data, &in) != nil {
		l.send(sess, factories.Error(constants.ReasonInvalidJSON))
		return
	}
	isTooLong := func(id string) bool { return len(id) > constants.PlayerGrantIDBytes }
	if len(in.GrantIDs) > constants.PlayerGrantsMax || slices.ContainsFunc(in.GrantIDs, isTooLong) {
		l.send(sess, factories.Error(constants.ReasonGrantListTooLarge))
		return
	}
	before := sess.Grants()
	sess.SetGrants(in.GrantIDs)
	account, _ := sess.Account()
	if l.grants == nil || account == "" || in.AccountHash != account {
		return
	}
	for id := range before {
		if !sess.Allows(id) {
			l.grants.EndGrant(rules.PlayerKey(account), id)
		}
	}
}
