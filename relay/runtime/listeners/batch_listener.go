package listeners

import (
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

const sequenceRestart = 1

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
	account, _ := sess.Account()
	if !l.batches.Fresh(account, env.Run, env.Origin, now) {
		l.counters.Duplicate()
		l.acknowledge(sess, env.Seq)
		return
	}
	if l.handled(conn, sess, env.Events, now) {
		l.acknowledge(sess, env.Seq)
		return
	}
	l.batches.Release(account, env.Run, env.Origin)
}

func (l *SocketListener) handled(conn *websocket.Conn, sess *state.Session, list []types.Event, now time.Time) bool {
	events := rules.IdentityFirst(list)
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
				return false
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
		return l.forwardTelemetry(conn, sess, telemetry, now)
	}
	return true
}

func (l *SocketListener) acknowledge(sess *state.Session, seq int64) {
	if seq > 0 {
		l.send(sess, factories.Ack(seq))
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

func (l *SocketListener) forwardTelemetry(conn *websocket.Conn, sess *state.Session, telemetry []types.Event, now time.Time) bool {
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
		return false
	}
	for _, ev := range telemetry {
		if !sess.Snapshots.Changed(ev.SnapshotKey(), ev.Hash) {
			l.counters.Duplicate()
			continue
		}
		l.forward(sess, clanID, ev, now)
	}
	return true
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
