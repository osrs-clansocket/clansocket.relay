package listeners

import (
	"context"
	"encoding/json"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/predicates"
	"relay/core/types"
	"relay/runtime/state"
)

const (
	unauthedRejectCap  = 50
	staleRejectCap     = 30
	loggedOutRejectCap = 30
	refuseWriteTimeout = time.Second
)

type rejectLimit struct {
	count  int
	cause  constants.Cause
	reason string
}

type refusal struct {
	reason string
	resend string
}

func refusalOf(reason predicates.Reason) *refusal {
	switch reason {
	case predicates.ReasonUnauthenticated, predicates.ReasonIdentityStale:
		return &refusal{string(reason), constants.ResendIdentity}
	default:
		return &refusal{string(reason), constants.ResendNever}
	}
}

func (l *SocketListener) refuse(sess *state.Session, seq int64, given refusal) {
	if seq <= 0 || l.send(sess, factories.Refused(seq, given.reason, given.resend)) {
		return
	}
	if given.resend != constants.ResendNever {
		sess.End()
	}
}

func (l *SocketListener) refuseThrottled(sess *state.Session, data []byte) {
	l.counters.Throttled()
	var head struct {
		Type string `json:"type"`
		Seq  int64  `json:"seq"`
	}
	if sess.Authenticated() && json.Unmarshal(data, &head) == nil && head.Type == constants.TypeBatch && head.Seq > 0 {
		l.refuse(sess, head.Seq, refusal{constants.ReasonRateLimit, constants.ResendPause})
		return
	}
	l.send(sess, factories.Error(constants.ReasonRateLimit))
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
	default:
		l.send(sess, factories.Error(string(reason)))
	}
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
