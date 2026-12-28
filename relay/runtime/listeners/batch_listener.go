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
	case constants.TypePlayerConsentResponse:
		l.handlePlayerResponse(sess, data, now)
	case constants.TypePlayerGrants:
		l.handlePlayerGrants(sess, data)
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
	var refused *refusal
	fresh := l.batches.Judge(account, env.Run, env.Origin, now, func() bool {
		if refused = l.priced(sess, len(env.Events), now); refused == nil {
			refused = l.handled(conn, sess, env, now)
		}
		return refused == nil
	})
	if refused != nil {
		l.refuse(sess, env.Seq, *refused)
		return
	}
	if !fresh {
		l.counters.Duplicate()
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
	var controls []types.Event
	for _, ev := range events {
		switch ev.Type {
		case constants.TypeIdentity:
			if refused := l.handleIdentity(conn, sess, ev, env.Run, now); refused != nil {
				return refused
			}
			controls = append(controls, ev)
		case constants.TypeLoginState:
			l.handleLoginState(sess, ev)
			controls = append(controls, ev)
		default:
			telemetry = append(telemetry, ev)
		}
	}
	refused := l.admitted(conn, sess, len(telemetry), now)
	if refused == nil || refused.resend == constants.ResendNever {
		l.forwardControls(sess, controls, now)
	}
	if refused == nil {
		l.forwardTelemetry(sess, telemetry, now)
		if sess.IsStateDue(now) {
			l.send(sess, factories.Reidentify())
		}
	}
	return refused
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

func (l *SocketListener) forwardControls(sess *state.Session, controls []types.Event, now time.Time) {
	if _, verified := sess.Clan(); !sess.Authenticated() || !verified && len(sess.Grants()) == 0 {
		return
	}
	for _, ev := range controls {
		l.forward(sess, ev, now)
	}
}

func (l *SocketListener) admitted(conn *websocket.Conn, sess *state.Session, telemetry int, now time.Time) *refusal {
	if telemetry == 0 {
		return nil
	}
	clanID, clanVerified := sess.Clan()
	admitted, reason := l.guard.Admit(predicates.Session{
		Authenticated: sess.Authenticated(),
		ClanID:        clanID,
		ClanVerified:  clanVerified,
		HasGrants:     len(sess.Grants()) > 0,
		Identity:      sess.Identity,
	}, now)
	if !admitted {
		l.counters.Refused(reason)
		l.answerRefusal(conn, sess, reason)
		return refusalOf(reason)
	}
	return nil
}

func (l *SocketListener) forwardTelemetry(sess *state.Session, telemetry []types.Event, now time.Time) {
	for _, ev := range telemetry {
		if !sess.Snapshots.Changed(ev.SnapshotKey(), ev.Hash) {
			l.counters.Duplicate()
			continue
		}
		l.forward(sess, ev, now)
	}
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

func (l *SocketListener) forward(sess *state.Session, ev types.Event, now time.Time) {
	l.counters.Accepted(ev.Type, now)
	tagged := types.Tagged{
		AccountHash: sess.Identity.AccountHash,
		EventType:   ev.Type,
		ReceivedAt:  now.UnixMilli(),
		Body:        ev.Fields,
	}
	if clanID, verified := sess.Clan(); verified {
		tagged.ClanID = clanID
		l.sink.Forward(tagged)
	}
	if grants := sess.Grants(); len(grants) > 0 && !constants.IsClanEvent(ev.Type) {
		tagged.ClanID = rules.PlayerKey(sess.Identity.AccountHash)
		tagged.Grants = grants
		l.sink.Forward(tagged)
	}
}
