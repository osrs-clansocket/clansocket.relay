package listeners

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/registries"
)

type keptSink struct{ got []types.Tagged }

func (s *keptSink) Forward(t types.Tagged) { s.got = append(s.got, t) }

func playerListener(sink Sink, claims ClaimSink) *SocketListener {
	return NewSocketListener(SocketConfig{Freshness: time.Hour}, registries.NewSessions(), sink, noopCounters{}, noopCounters{}, Consents{Claims: claims})
}

func frameOf(t *testing.T, fields map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAnEventReachesTheClanAndThePlayersServices(t *testing.T) {
	player := rules.PlayerKey("benchhash")
	clan := rules.FoldClan("Bench Clan")
	for name, c := range map[string]struct {
		event    string
		isInClan bool
		grants   []string
		want     []string
	}{
		"a clan alone":               {"xp_gained", true, nil, []string{clan}},
		"a clan and an approval":     {"xp_gained", true, []string{"g"}, []string{clan, player}},
		"an approval with no clan":   {"xp_gained", false, []string{"g"}, []string{player}},
		"neither":                    {"xp_gained", false, nil, nil},
		"clan chat with an approval": {"chat", true, []string{"g"}, []string{clan}},
	} {
		sink := &keptSink{}
		sess := identifiedSession(time.Now())
		sess.SetClan(map[bool]string{true: clan}[c.isInClan], c.isInClan)
		sess.SetGrants(c.grants)
		playerListener(sink, nil).consume(nil, sess, frameOf(t, batch(1, map[string]any{"type": c.event})))

		var keys []string
		for _, sent := range sink.got {
			keys = append(keys, sent.ClanID)
			if isPlayers := sent.ClanID == player; isPlayers != sent.Grants["g"] {
				t.Errorf("%s: the event under %q carries the approvals %v", name, sent.ClanID, sent.Grants)
			}
		}
		if fmt.Sprint(keys) != fmt.Sprint(c.want) {
			t.Errorf("%s reached %v, want %v", name, keys, c.want)
		}
	}
}

func TestAChangedClanReceivesThePresentSnapshot(t *testing.T) {
	sink := &keptSink{}
	l := playerListener(sink, nil)
	sess := identifiedSession(time.Now())
	stats := map[string]any{"type": "stats", "hash": "same"}
	sends := func(seq int, clan string, want int) {
		t.Helper()
		l.consume(nil, sess, frameOf(t, batch(seq, identityEvent("benchhash", "BenchRsn", clan, "Owner"), stats)))
		count := 0
		for _, sent := range sink.got {
			if sent.EventType == "stats" {
				count++
			}
		}
		if count != want {
			t.Errorf("after batch %d for %q the clans received %d snapshots, want %d", seq, clan, count, want)
		}
	}

	sends(1, "Bench Clan", 1)
	sends(2, "Bench Clan", 1)
	sends(3, "Other Clan", 2)
	sends(4, "Other Clan", 2)
}

func TestAPlayersConfirmationOpensTheStreamAtOnce(t *testing.T) {
	claims := &fakeClaimSink{}
	l := playerListener(&keptSink{}, claims)
	sess := identifiedSession(time.Now())

	l.consume(nil, sess, frameOf(t, map[string]any{"type": constants.TypePlayerConsentResponse, "requestId": 5, "action": "reject"}))
	if claims.count() != 0 || len(sess.Grants()) != 0 {
		t.Fatal("a rejection gave an approval")
	}
	l.consume(nil, sess, frameOf(t, map[string]any{"type": constants.TypePlayerConsentResponse, "requestId": 5, "action": constants.ActionConfirm}))
	if claims.count() != 1 || claims.calls[0].id != 5 || claims.calls[0].confirmer.AccountHash != "benchhash" || claims.calls[0].confirmer.RSN != "BenchRsn" {
		t.Fatalf("the claim was answered by %+v", claims.calls)
	}
	if !sess.Allows("grant-new") {
		t.Error("the confirmed approval does not hold")
	}
	if told := <-sess.Out; told.Type != constants.TypePlayerGrant {
		t.Errorf("the plugin received %q and cannot save the approval", told.Type)
	}
}

func TestTheSavedListIsTakenWholeOrRefusedWhole(t *testing.T) {
	l := playerListener(&keptSink{}, nil)
	sess := identifiedSession(time.Now())
	listed := func(count int) []byte {
		ids := make([]string, count)
		for i := range ids {
			ids[i] = fmt.Sprintf("grant-%d", i)
		}
		return frameOf(t, map[string]any{"type": constants.TypePlayerGrants, constants.FieldGrantIDs: ids})
	}

	l.consume(nil, sess, listed(constants.PlayerGrantsMax))
	if len(sess.Grants()) != constants.PlayerGrantsMax || len(sess.Out) != 0 {
		t.Fatalf("the session holds %d approvals and %d answers", len(sess.Grants()), len(sess.Out))
	}
	l.consume(nil, sess, listed(1))
	l.consume(nil, sess, listed(constants.PlayerGrantsMax+1))
	if len(sess.Grants()) != 1 {
		t.Errorf("a list past the limit left %d approvals, want the 1 before it", len(sess.Grants()))
	}
	long := strings.Repeat("g", constants.PlayerGrantIDBytes+1)
	l.consume(nil, sess, frameOf(t, map[string]any{"type": constants.TypePlayerGrants, constants.FieldGrantIDs: []string{long}}))
	if sess.Allows(long) || !sess.Allows("grant-0") {
		t.Error("an id longer than any grant's was taken")
	}
	for range 2 {
		if answer := <-sess.Out; answer.Type != factories.Error(constants.ReasonGrantListTooLarge).Type {
			t.Errorf("a refused list was answered with %q", answer.Type)
		}
	}
	l.consume(nil, sess, listed(0))
	if len(sess.Grants()) != 0 {
		t.Error("an empty list left an approval")
	}
}
