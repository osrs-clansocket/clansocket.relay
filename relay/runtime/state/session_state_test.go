package state

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/throttling"
)

func passed[T any](t *testing.T, held T) T {
	t.Helper()
	text, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	var read T
	if err := json.Unmarshal(text, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestAPassedSessionGoesOnWhereItStood(t *testing.T) {
	opened := time.Now().Add(-time.Hour)
	former := &Session{
		ID: "one", OpenedAt: opened, LastSeq: 41, Rejects: types.RejectCounts{Unauthed: 1, Stale: 2, LoggedOut: 3},
		Identity: types.Identity{AccountHash: "7", RSN: "Some One", ClanName: "The Clan", LoggedIn: true, ObservedAt: 9},
		Bucket:   throttling.NewBucket(5, 0, opened), Snapshots: caches.NewSnapshots(),
	}
	former.MarkAuthenticated()
	former.SetClan("the clan", true)
	former.SetAccount("7", "Some One")
	former.SetRun("run")
	former.SetPluginVersion("1.1.0")
	former.Bucket.AllowWhole(4, opened)
	former.Snapshots.Changed("gear", "red")

	ended := false
	next, err := SessionOf(passed(t, former.State()), make(chan types.Frame, 1), func() { ended = true })
	if err != nil {
		t.Fatal(err)
	}
	clan, verified := next.Clan()
	account, rsn := next.Account()
	if clan != "the clan" || !verified || account != "7" || rsn != "some one" || next.PluginVersion() != "1.1.0" {
		t.Errorf("the session names %q %v %q %q %q", clan, verified, account, rsn, next.PluginVersion())
	}
	if next.ID != "one" || next.LastSeq != 41 || next.Rejects != former.Rejects || next.Identity != former.Identity || !next.OpenedAt.Equal(opened) {
		t.Errorf("the session holds %+v", next.State())
	}
	if next.MarkAuthenticated() {
		t.Error("the session counts as new")
	}
	if !next.Yield("7", "run") {
		t.Error("the session forgot its run")
	}
	now := time.Now()
	if !next.Bucket.Allow(now) || next.Bucket.Allow(now) {
		t.Error("the bucket holds another count than one")
	}
	if next.Snapshots.Changed("gear", "red") || !next.Snapshots.Changed("gear", "blue") {
		t.Error("the snapshots are read as others")
	}
	if next.End(); !ended || cap(next.Out) != 1 {
		t.Error("the session ends another connection")
	}
}

func TestASessionWithADamagedDigestIsRefused(t *testing.T) {
	whole := strings.Repeat("0f", 32)
	for name, digests := range map[string]map[string]string{
		"a short key":   {"ab": whole},
		"a short value": {whole: "ab"},
		"no number":     {whole: "zz" + whole[2:]},
	} {
		if _, err := SessionOf(types.SessionState{Snapshots: digests}, nil, nil); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}

func TestAPassedSubscriberReceivesWhatItAskedFor(t *testing.T) {
	former := NewSubscription("two", "the clan", []string{"loot", "chat"}, 1)
	former.GrantID, former.Consumer, former.OpenedAt = "grant", "key", time.Now()
	former.Subscribe([]string{"loot", "level"})
	next := SubscriptionOf(passed(t, former.State()), 3)
	if next.ID != "two" || next.ClanID != "the clan" || next.GrantID != "grant" || next.Consumer != "key" || cap(next.Out) != 3 {
		t.Errorf("the subscriber holds %+v", next.State())
	}
	for event, wanted := range map[string]bool{"loot": true, "chat": false, "level": false} {
		if next.Accepts(event) != wanted {
			t.Errorf("%s is accepted: %v", event, !wanted)
		}
	}
	open := SubscriptionOf(passed(t, NewSubscription("three", "the clan", nil, 1).State()), 1)
	if !open.Accepts("any") {
		t.Error("a subscriber with no choice of its own receives nothing")
	}
}

func TestPassedMarksAndRevocationsHold(t *testing.T) {
	now := time.Now()
	former := NewBatches(time.Minute)
	former.Judge("7", "run", 5, now, func() bool { return true })
	next := NewBatches(time.Minute)
	next.Take(passed(t, former.State()))
	taken := func() bool { t.Error("a repeated batch is judged again"); return true }
	if next.Judge("7", "run", 5, now, taken) || next.Count() != 1 {
		t.Error("a batch the former relay took is taken again")
	}
	if !next.Judge("7", "run", 6, now, func() bool { return true }) {
		t.Error("the next batch is dropped")
	}
	next.Prune(now.Add(2 * time.Minute))
	if next.Count() != 0 {
		t.Error("a passed mark never ages")
	}

	revoked := NewRevocations()
	revoked.Revoke("grant", now.Add(time.Hour).UnixMilli(), now)
	other := NewRevocations()
	other.Take(passed(t, revoked.State()))
	if !other.Revoked("grant", now) || other.Revoked("another", now) || other.Revoked("grant", now.Add(2*time.Hour)) {
		t.Error("the revocations are read as others")
	}
}
