package registries

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"relay/core/constants"
	"relay/core/rules"
)

func openWindow(t *testing.T, d *DataRequests) (int64, <-chan Decision, <-chan struct{}) {
	t.Helper()
	id, decided, done, ok := d.Open(DataRequestOpening{ClanID: "clan-1", AccountHash: "h-1", Switches: []string{"streamBank", "streamLoot"}})
	if !ok {
		t.Fatal("the registry refused the first request for a member")
	}
	return id, decided, done
}

func TestByteCapEndsTheRequest(t *testing.T) {
	d := NewDataRequests(40)
	id, _, done := openWindow(t, d)
	d.Respond(id, "clan-1", "h-1", constants.ActionConfirm)

	if !d.Collect(id, "clan-1", "h-1", "streamBank", json.RawMessage(`{"type":"bank_open","items":[1]}`)) {
		t.Fatal("the first item under the cap was refused")
	}
	if d.Collect(id, "clan-1", "h-1", "streamLoot", json.RawMessage(`{"type":"loot","items":[1,2,3]}`)) {
		t.Fatal("an item past the cap was kept")
	}
	select {
	case <-done:
	default:
		t.Fatal("the cap did not end the request")
	}
	if answer := d.Close(id); len(answer.Items) != 1 || answer.Missing[0] != "streamLoot" {
		t.Fatalf("the capped request answered %+v, want the item under the cap", answer)
	}
}

func TestAMemberHasOneOpenRequestAmongManyCallers(t *testing.T) {
	const callers, rounds = 16, 50
	d := NewDataRequests(1 << 10)
	for range rounds {
		var opened, held atomic.Int64
		sideBySide(callers, func(int) {
			id, _, _, ok := d.Open(DataRequestOpening{ClanID: "clan-1", AccountHash: "h-1"})
			if ok {
				opened.Add(1)
				held.Store(id)
			}
		})
		if opened.Load() != 1 {
			t.Fatalf("%d callers opened a request for one member, want 1", opened.Load())
		}
		d.Close(held.Load())
	}
}

func TestTheByteCapHoldsWhileItemsAndEndingsArriveTogether(t *testing.T) {
	const kept, senders = 5, 16
	item := json.RawMessage(`{"type":"bank_open"}`)
	d := NewDataRequests(kept*len(item) + 1)
	id, _, done := openWindow(t, d)
	d.Respond(id, "clan-1", "h-1", constants.ActionConfirm)

	sideBySide(senders, func(int) { d.Collect(id, "clan-1", "h-1", "streamBank", item) })
	sideBySide(senders, func(worker int) {
		if worker%2 == 0 {
			d.Gone("h-1")
			return
		}
		d.Respond(id, "clan-1", "h-1", constants.ActionStop)
	})

	select {
	case <-done:
	default:
		t.Fatal("the request stands open after its endings")
	}
	if answer := d.Close(id); len(answer.Items) != kept {
		t.Fatalf("the request kept %d items under a cap of %d", len(answer.Items), kept)
	}
}

func TestLogoutDuringThePromptIsGone(t *testing.T) {
	d := NewDataRequests(1 << 10)
	_, decided, _ := openWindow(t, d)
	d.Gone("h-1")
	if got := <-decided; got != DecisionGone {
		t.Fatalf("a logout during the prompt decided %v, want gone", got)
	}
}

func TestAPlayersDataRequestIsAnsweredFromAnyClan(t *testing.T) {
	d := NewDataRequests(1 << 10)
	id, decided, _, ok := d.Open(DataRequestOpening{ClanID: rules.PlayerKey("7"), AccountHash: "7", Switches: []string{"streamBank"}})
	if !ok {
		t.Fatal("the registry refused the first request for the player")
	}
	d.Respond(id, "any clan", "8", constants.ActionConfirm)
	if len(decided) != 0 {
		t.Fatal("another account decided the player's request")
	}
	d.Respond(id, "any clan", "7", constants.ActionConfirm)
	if len(decided) != 1 {
		t.Fatal("the player's own answer was not taken")
	}
	if !d.Collect(id, "", "7", "streamBank", json.RawMessage(`{"type":"bank_open"}`)) {
		t.Fatal("an item the player sent with no clan was refused")
	}
}

func TestItemFromAnotherMemberIsRefused(t *testing.T) {
	d := NewDataRequests(1 << 10)
	id, _, _ := openWindow(t, d)
	d.Respond(id, "clan-1", "h-1", constants.ActionConfirm)
	if d.Collect(id, "clan-1", "h-2", "streamBank", json.RawMessage(`{"type":"bank_open"}`)) {
		t.Fatal("the registry kept an item another member sent")
	}
}
