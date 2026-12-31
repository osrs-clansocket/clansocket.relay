package listeners

import (
	"encoding/json"
	"time"

	"relay/core/constants"
	"relay/core/types"
	"relay/runtime/state"
)

func (l *SocketListener) handleClaimResponse(sess *state.Session, data []byte, now time.Time) {
	if l.claims == nil {
		return
	}
	var in struct {
		RequestID int64           `json:"requestId"`
		Action    string          `json:"action"`
		ClanProof json.RawMessage `json:"clanProof"`
	}
	if json.Unmarshal(data, &in) != nil || in.Action != constants.ActionConfirm {
		return
	}
	clanID, _ := sess.Clan()
	l.claims.Complete(in.RequestID, clanID, types.Confirmer{
		RSN:       sess.Identity.RSN,
		ClanRank:  sess.Identity.ClanRank,
		ClanProof: in.ClanProof,
	}, now)
}

func (l *SocketListener) handleVerifyResponse(sess *state.Session, data []byte) {
	if l.verifies == nil {
		return
	}
	var in struct {
		RequestID int64  `json:"requestId"`
		Action    string `json:"action"`
	}
	if json.Unmarshal(data, &in) != nil || in.Action != constants.ActionConfirm {
		return
	}
	clanID, _ := sess.Clan()
	l.verifies.Complete(in.RequestID, clanID, sess.Identity.RSN, sess.Identity.AccountHash)
}
