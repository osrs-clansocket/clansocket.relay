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
		l.refuseThrottled(sess, data)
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
	refused := l.priced(sess, len(env.Events), now)
	if refused == nil {
		refused = l.handled(conn, sess, env, now)
	}
	if refused != nil {
		l.batches.Release(account, env.Run, env.Origin)
		l.refuse(sess, env.Seq, *refused)
		return
	}
	l.acknowledge(sess, env.Seq)
}

func (l *SocketListener) priced(sess *state.Session, events int, now time.Time) *refusal {
	if l.cfg.AuthedBurst > 0 && float64(events) > l.cfg.AuthedBurst {
		l.counters.Throttled()
		return &refusal{constants.ReasonBatchTooLarge, constants.ResendNever}
	}
	if !sess.Bucket.AllowWhole(events, now) {
		l.counters.Throttled()
		return &refusal{constants.ReasonRateLimit, constants.ResendPause}
	}
	return nil
}

func (l *SocketListener) handled(conn *websocket.Conn, sess *state.Session, env types.Envelope, now time.Time) *refusal {
	events := rules.IdentityFirst(env.Events)
	telemetry := make([]types.Event, 0, len(events))
	for _, ev := range events {
		switch ev.Type {
		case constants.TypeIdentity:
			if refused := l.handleIdentity(conn, sess, ev, env.Run, now); refused != nil {
				return refused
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
	return nil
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

func (l *SocketListener) forwardControl(sess *state.Session, ev types.Event, now time.Time) {
	clanID, verified := sess.Clan()
	if !sess.Authenticated() || !verified {
		return
	}
	l.forward(sess, clanID, ev, now)
}

func (l *SocketListener) forwardTelemetry(conn *websocket.Conn, sess *state.Session, telemetry []types.Event, now time.Time) *refusal {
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
		return refusalOf(reason)
	}
	for _, ev := range telemetry {
		if !sess.Snapshots.Changed(ev.SnapshotKey(), ev.Hash) {
			l.counters.Duplicate()
			continue
		}
		l.forward(sess, clanID, ev, now)
	}
	return nil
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
