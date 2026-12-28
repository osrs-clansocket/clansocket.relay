package state

import (
	"encoding/json"
	"testing"
	"time"

	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/throttling"
)

func grantedSession(ids ...string) *Session {
	sess := &Session{ID: "one", OpenedAt: time.Now(), Bucket: throttling.NewBucket(1, 0, time.Now()), Snapshots: caches.NewSnapshots()}
	sess.SetGrants(ids)
	return sess
}

func TestAnApprovalOutlivesTheHandover(t *testing.T) {
	former := grantedSession("grant-2", "grant-1")
	next, err := SessionOf(passed(t, former.State()), nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if !next.Allows("grant-1") || !next.Allows("grant-2") || next.Allows("grant-3") {
		t.Errorf("the next relay holds the approvals %v", next.Grants())
	}
}

func TestASessionOfAFormerRelayIsReadWithNoApproval(t *testing.T) {
	var held types.SessionState
	if err := json.Unmarshal([]byte(`{"id":"one"}`), &held); err != nil {
		t.Fatal(err)
	}
	next, err := SessionOf(held, nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Grants()) != 0 || next.Allows("") {
		t.Errorf("a session with no approval holds %v", next.Grants())
	}
}

func TestANewApprovalLetsTheSnapshotsPassAgain(t *testing.T) {
	sess := grantedSession("grant-1", "grant-2")
	sess.Snapshots.Changed("gear", "red")

	sess.SetGrants([]string{"grant-1"})
	if sess.Allows("grant-2") {
		t.Error("an approval the player ended still holds")
	}
	if sess.Snapshots.Changed("gear", "red") {
		t.Error("an ended approval let a sent snapshot pass again")
	}

	held := sess.Grants()
	sess.AllowGrant("grant-3")
	if !sess.Snapshots.Changed("gear", "red") {
		t.Error("the new service never receives the present gear")
	}
	if len(held) != 1 || !sess.Allows("grant-1") || !sess.Allows("grant-3") {
		t.Errorf("the set read before is %v and the present one %v", held, sess.Grants())
	}
}
