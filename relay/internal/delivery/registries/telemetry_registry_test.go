package registries

import (
	"encoding/json"
	"testing"

	"clansocket-go-app/internal/ingest/constants"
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

func TestLogoutDuringThePromptIsGone(t *testing.T) {
	d := NewDataRequests(1 << 10)
	_, decided, _ := openWindow(t, d)
	d.Gone("h-1")
	if got := <-decided; got != DecisionGone {
		t.Fatalf("a logout during the prompt decided %v, want gone", got)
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
