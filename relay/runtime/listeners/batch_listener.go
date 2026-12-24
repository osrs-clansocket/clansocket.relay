package listeners

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/predicates"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

const (
	unauthedRejectCap  = 50
	staleRejectCap     = 30
	loggedOutRejectCap = 30
	refuseWriteTimeout = time.Second
	sequenceRestart    = 1
)

func (l *SocketListener) consume(conn *websocket.Conn, sess *state.Session, data []byte) {
	now := time.Now()
	if !sess.Bucket.Allow(now) {
		l.counters.Throttled()
		l.send(sess, factories.Error(constants.ReasonRateLimit))
		return
	}

	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &head) != nil {
		l.send(sess, factories.Error(constants.ReasonInvalidJSON))
		return
	}

	switch head.Type {
	case constants.TypeHello:
		l.handleHello(conn, sess, data)
	case constants.TypeBatch:
		l.handleBatch(conn, sess, data, now)
	case constants.TypeClaimResponse:
		l.handleClaimResponse(sess, data, now)
	case constants.TypeRSNVerifyResponse:
		l.handleVerifyResponse(sess, data)
	case constants.TypeClanConfigReq:
		l.handleConfigRequest(sess, data, now)
	case constants.TypeDataRequestResponse:
		l.handleDataResponse(sess, data)
	case constants.TypeDataRequestItems:
		l.handleDataItems(sess, data)
	default:
		l.send(sess, factories.Error(constants.ReasonUnknownType))
	}
}

func (l *SocketListener) handleHello(conn *websocket.Conn, sess *state.Session, data []byte) {
	var in struct {
		ProtocolVersion *int `json:"protocolVersion"`
	}
	if json.Unmarshal(data, &in) == nil && in.ProtocolVersion != nil && *in.ProtocolVersion != constants.ProtocolVersion {
		l.refuseNow(conn, sess, constants.CauseProtocolMismatch, fmt.Sprintf("%s: client=%d server=%d", constants.ReasonProtocolPrefix, *in.ProtocolVersion, constants.ProtocolVersion))
		return
	}
	l.send(sess, factories.Welcome(sess.ID))
}

func (l *SocketListener) handleBatch(conn *websocket.Conn, sess *state.Session, data []byte, now time.Time) {
	var env types.Envelope
	if json.Unmarshal(data, &env) != nil {
		l.send(sess, factories.Error(constants.ReasonInvalidJSON))
		return
	}
	if !acceptSequence(sess, env.Seq) {
		l.counters.Duplicate()
		return
	}

	events := rules.IdentityFirst(env.Events)
	telemetry := make([]types.Event, 0, len(events))
	for _, ev := range events {
		if !sess.Bucket.Allow(now) {
			l.counters.Throttled()
			l.send(sess, factories.Error(constants.ReasonRateLimit))
			break
		}
		switch ev.Type {
		case constants.TypeIdentity:
			if !l.handleIdentity(conn, sess, ev, now) {
				return
			}
			l.forwardControl(sess, ev, now)
		case constants.TypeLoginState:
			l.handleLoginState(sess, ev)
			l.forwardControl(sess, ev, now)
		default:
			telemetry = append(telemetry, ev)
		}
	}
	if len(telemetry) > 0 {
		l.forwardTelemetry(conn, sess, telemetry, now)
	}
}

func acceptSequence(sess *state.Session, seq int64) bool {
	if seq <= 0 {
		return true
	}
	if seq != sequenceRestart && seq <= sess.LastSeq {
		return false
	}
	sess.LastSeq = seq
	return true
}

func (l *SocketListener) handleIdentity(conn *websocket.Conn, sess *state.Session, ev types.Event, now time.Time) bool {
	var in struct {
		RSN           string `json:"rsn"`
		AccountHash   string `json:"accountHash"`
		ClanName      string `json:"clanName"`
		ClanRank      string `json:"clanRank"`
		PluginVersion string `json:"pluginVersion"`
	}
	if err := json.Unmarshal(ev.Fields, &in); err != nil || in.AccountHash == "" {
		return true
	}

	held, _ := sess.Account()
	if held != "" && held != in.AccountHash {
		l.refuseNow(conn, sess, constants.CauseAccountChanged, constants.ReasonAccountChanged)
		return false
	}
	if held == "" && !l.cap.Acquire(in.AccountHash) {
		l.counters.Refused(predicates.ReasonUnauthenticated)
		return true
	}

	sess.SetAccount(in.AccountHash, in.RSN)
	sess.SetPluginVersion(in.PluginVersion)
	sess.Identity.AccountHash = in.AccountHash
	sess.Identity.RSN = in.RSN
	sess.Identity.ClanName = in.ClanName
	sess.Identity.ClanRank = in.ClanRank
	sess.Identity.PluginVersion = in.PluginVersion
	sess.Identity.LoggedIn = true
	sess.Identity.ObservedAt = now.UnixMilli()
	sess.Rejects.Stale = 0
	sess.Rejects.LoggedOut = 0
	if sess.MarkAuthenticated() {
		sess.Bucket.Reconfigure(l.cfg.AuthedBurst, l.cfg.AuthedRefill, now)
		l.sockets.Authenticated()
	}

	clan := rules.FoldClan(in.ClanName)
	sess.SetClan(clan, clan != "")
	l.send(sess, factories.IdentityOK())
	return true
}

func (l *SocketListener) handleLoginState(sess *state.Session, ev types.Event) {
	var in struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(ev.Fields, &in); err != nil {
		return
	}
	switch in.State {
	case constants.StateLoggedIn:
		sess.Identity.LoggedIn = true
		sess.Rejects.LoggedOut = 0
	case constants.StateLoginScreen:
		sess.Identity.LoggedIn = false
		l.accountLoggedOut(sess)
	}
}

func (l *SocketListener) forwardControl(sess *state.Session, ev types.Event, now time.Time) {
	clanID, verified := sess.Clan()
	if !sess.Authenticated() || !verified {
		return
	}
	l.forward(sess, clanID, ev, now)
}

func (l *SocketListener) forwardTelemetry(conn *websocket.Conn, sess *state.Session, telemetry []types.Event, now time.Time) {
	clanID, clanVerified := sess.Clan()
	admitted, reason := l.guard.Admit(predicates.Session{
		Authenticated: sess.Authenticated(),
		ClanID:        clanID,
		ClanVerified:  clanVerified,
		Identity:      sess.Identity,
	}, now)
	if !admitted {
		l.counters.Refused(reason)
		l.answerRefusal(conn, sess, reason)
		return
	}
	for _, ev := range telemetry {
		if !sess.Snapshots.Changed(ev.SnapshotKey(), ev.Hash) {
			l.counters.Duplicate()
			continue
		}
		l.forward(sess, clanID, ev, now)
	}
}

func (l *SocketListener) answerRefusal(conn *websocket.Conn, sess *state.Session, reason predicates.Reason) {
	switch reason {
	case predicates.ReasonUnauthenticated:
		sess.Rejects.Unauthed++
		l.answerOrClose(conn, sess, factories.Error(constants.ReasonAuthRequired), sess.Rejects.Unauthed, rejectLimit{unauthedRejectCap, constants.CauseUnauthedFlood, constants.ReasonUnauthedFlood})
	case predicates.ReasonIdentityStale:
		sess.Rejects.Stale++
		l.answerOrClose(conn, sess, factories.Reidentify(), sess.Rejects.Stale, rejectLimit{staleRejectCap, constants.CauseReidentifyIgnored, constants.ReasonReidentifyIdle})
	case predicates.ReasonLoggedOut:
		sess.Rejects.LoggedOut++
		l.answerOrClose(conn, sess, factories.Error(constants.ReasonNotLoggedIn), sess.Rejects.LoggedOut, rejectLimit{loggedOutRejectCap, constants.CauseLoggedOutFlood, constants.ReasonLoggedOutFlood})
	case predicates.ReasonClanUnverified:
	}
}

type rejectLimit struct {
	count  int
	cause  constants.Cause
	reason string
}

func (l *SocketListener) answerOrClose(conn *websocket.Conn, sess *state.Session, answer types.Frame, count int, limit rejectLimit) {
	if count >= limit.count {
		l.refuseNow(conn, sess, limit.cause, limit.reason)
		return
	}
	l.send(sess, answer)
}

func (l *SocketListener) refuseNow(conn *websocket.Conn, sess *state.Session, cause constants.Cause, reason string) {
	sess.Closing.Mark(cause)
	ctx, cancel := context.WithTimeout(context.Background(), refuseWriteTimeout)
	defer cancel()
	if data, err := json.Marshal(factories.Error(reason)); err == nil && conn.Write(ctx, websocket.MessageText, data) == nil {
		l.sockets.Sent(len(data), time.Now())
	}
	_ = conn.Close(websocket.StatusPolicyViolation, reason)
}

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

func (l *SocketListener) handleConfigRequest(sess *state.Session, data []byte, now time.Time) {
	clanID, verified := sess.Clan()
	if !sess.Authenticated() || !verified {
		l.counters.Refused(predicates.ReasonUnauthenticated)
		return
	}
	l.counters.Accepted(constants.TypeClanConfigReq, now)
	l.sink.Forward(types.Tagged{
		ClanID:      clanID,
		AccountHash: sess.Identity.AccountHash,
		EventType:   constants.TypeClanConfigReq,
		ReceivedAt:  now.UnixMilli(),
		Body:        data,
	})
}

func (l *SocketListener) forward(sess *state.Session, clanID string, ev types.Event, now time.Time) {
	l.counters.Accepted(ev.Type, now)
	l.sink.Forward(types.Tagged{
		ClanID:      clanID,
		AccountHash: sess.Identity.AccountHash,
		EventType:   ev.Type,
		ReceivedAt:  now.UnixMilli(),
		Body:        ev.Fields,
	})
}
