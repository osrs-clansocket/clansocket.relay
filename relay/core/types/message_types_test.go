package types

import (
	"encoding/json"
	"testing"
)

func TestEventCapturesItsBodyAndSnapshotKey(t *testing.T) {
	raw := `{"type":"container","hash":"abc","containerLabel":"inventory","items":[]}`

	var e Event
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatalf("event did not decode: %v", err)
	}
	if e.Type != "container" || e.Hash != "abc" || e.SnapshotKey() != "container:inventory" {
		t.Fatalf("head fields wrong: type=%q hash=%q key=%q", e.Type, e.Hash, e.SnapshotKey())
	}

	var body map[string]any
	if err := json.Unmarshal(e.Fields, &body); err != nil {
		t.Fatalf("captured body is not an object: %v", err)
	}
	if body["containerLabel"] != "inventory" || body["items"] == nil {
		t.Fatalf("the event's own fields did not survive capture: %v", body)
	}
}

func TestEnvelopeCarriesEveryEventBody(t *testing.T) {
	raw := `{"type":"batch","seq":3,"tick":100,"events":[
		{"type":"loot","items":[]},
		{"type":"xp_gained","skill":"Attack","delta":50}
	]}`

	var env Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("envelope did not decode: %v", err)
	}
	if env.Seq != 3 || len(env.Events) != 2 {
		t.Fatalf("decoded seq %d with %d events, want 3 and 2", env.Seq, len(env.Events))
	}
	for _, e := range env.Events {
		if len(e.Fields) == 0 {
			t.Fatalf("event %q carried an empty body", e.Type)
		}
	}
}

func TestFrameRoundTripsFlat(t *testing.T) {
	in := Frame{Type: "broadcast", Fields: map[string]json.RawMessage{"message": json.RawMessage(`"hi"`)}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("frame did not marshal: %v", err)
	}
	if string(raw) != `{"message":"hi","type":"broadcast"}` {
		t.Fatalf("the frame marshalled as %s, want its fields flat beside type", raw)
	}
	var out Frame
	if err := json.Unmarshal(raw, &out); err != nil || out.Type != "broadcast" || string(out.Field("message")) != `"hi"` {
		t.Fatalf("the frame did not round-trip: %+v (%v)", out, err)
	}
}
