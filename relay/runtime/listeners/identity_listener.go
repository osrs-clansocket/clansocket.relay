package listeners

import (
	"encoding/json"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/predicates"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

func (l *SocketListener) replaces(accountHash, run string) bool {
	old, ok := l.sessions.Yielded(accountHash, run)
	if !ok {
		return false
	}
	old.Closing.Mark(constants.CauseReplaced)
	old.End()
	return true
}

func (l *SocketListener) handleIdentity(conn *websocket.Conn, sess *state.Session, ev types.Event, run string, now time.Time) *refusal {
	var in struct {
		RSN           string `json:"rsn"`
		AccountHash   string `json:"accountHash"`
		ClanName      string `json:"clanName"`
		ClanRank      string `json:"clanRank"`
		PluginVersion string `json:"pluginVersion"`
	}
	if err := json.Unmarshal(ev.Fields, &in); err != nil || in.AccountHash == "" {
		return nil
	}

	held, _ := sess.Account()
	if held != "" && held != in.AccountHash {
		l.refuseNow(conn, sess, constants.CauseAccountChanged, constants.ReasonAccountChanged)
		return &refusal{constants.ReasonAccountChanged, constants.ResendNever}
	}
	yielded := held == "" && sess.Authenticated()
	if yielded || held == "" && !l.cap.Acquire(in.AccountHash) && !l.replaces(in.AccountHash, run) {
		l.counters.Refused(predicates.ReasonUnauthenticated)
		return refusalOf(predicates.ReasonUnauthenticated)
	}

	sess.SetAccount(in.AccountHash, in.RSN)
	sess.SetRun(run)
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
	former, _ := sess.Clan()
	if renews := sess.TakeRenewal(); renews || former != clan {
		sess.Snapshots.Forget()
	}
	sess.SetClan(clan, clan != "")
	l.send(sess, factories.IdentityOK())
	return nil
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
