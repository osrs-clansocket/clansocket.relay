package types

import (
	"encoding/json"
	"testing"
)

func TestEventCapturesItsBody(t *testing.T) {
	raw := `{"type":"identity","dedupHash":"abc","rsn":"Bane","clanName":"Varietyz"}`

	var e Event
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatalf("event did not decode: %v", err)
	}

	if e.Type != "identity" || e.DedupHash != "abc" {
		t.Fatalf("head fields wrong: type=%q dedup=%q", e.Type, e.DedupHash)
	}

	var body map[string]any
	if err := json.Unmarshal(e.Fields, &body); err != nil {
		t.Fatalf("captured body is not an object: %v", err)
	}
	if body["rsn"] != "Bane" || body["clanName"] != "Varietyz" {
		t.Fatalf("the event's own fields did not survive capture: %v", body)
	}
}

func TestEnvelopeCarriesEveryEventBody(t *testing.T) {
	raw := `{"seq":3,"tick":100,"events":[
		{"type":"loot","itemId":4151},
		{"type":"xp","skill":"attack","gained":50}
	]}`

	var env Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("envelope did not decode: %v", err)
	}
	if len(env.Events) != 2 {
		t.Fatalf("decoded %d events, want 2", len(env.Events))
	}
	for _, e := range env.Events {
		if len(e.Fields) == 0 {
			t.Fatalf("event %q carried an empty body", e.Type)
		}
	}
}
