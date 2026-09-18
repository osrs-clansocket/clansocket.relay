package factories

import (
	"encoding/json"
	"strings"
	"testing"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/types"
)

func wire(t *testing.T, f types.Frame) map[string]any {
	t.Helper()
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("frame did not marshal: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("frame is not an object: %v", err)
	}
	return out
}

func payloadOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	p, ok := m[constants.FieldPayload].(map[string]any)
	if !ok {
		t.Fatalf("frame carries no object payload: %v", m)
	}
	return p
}

func TestBroadcastCarriesTheMessage(t *testing.T) {
	m := wire(t, Broadcast("hello clan"))
	if m[constants.FieldType] != constants.TypeBroadcast {
		t.Fatalf("type is %v, want %s", m[constants.FieldType], constants.TypeBroadcast)
	}
	if payloadOf(t, m)[constants.FieldMessage] != "hello clan" {
		t.Fatalf("the message did not survive: %v", m)
	}
}

func TestClanReminderNamesReasonAndClan(t *testing.T) {
	p := payloadOf(t, wire(t, ClanReminder("not_registered", "Varietyz")))
	if p[constants.FieldReason] != "not_registered" || p[constants.FieldClanName] != "Varietyz" {
		t.Fatalf("reason or clan name wrong: %v", p)
	}
}

func TestClanConfigRequestHasNoPayload(t *testing.T) {
	m := wire(t, ClanConfigRequest())
	if m[constants.FieldType] != constants.TypeClanConfigReq {
		t.Fatalf("type is %v", m[constants.FieldType])
	}
	if _, present := m[constants.FieldPayload]; present {
		t.Fatalf("a request with no fields still carried a payload: %v", m)
	}
}

func TestClanConfigPushPassesThePresetThrough(t *testing.T) {
	preset := json.RawMessage(`{"slots":[1,2,3]}`)
	m := wire(t, ClanConfigPush(preset))
	if m[constants.FieldType] != constants.TypeClanConfigPush {
		t.Fatalf("type is %v", m[constants.FieldType])
	}
	if payloadOf(t, m)["slots"] == nil {
		t.Fatalf("the preset payload was not passed through: %v", m)
	}
}

func TestRSNVerifyRequestCarriesItsCorrelation(t *testing.T) {
	p := payloadOf(t, wire(t, RSNVerifyRequest(1, "OSRS Clans", "Bane", 1700000000000)))
	if p[constants.FieldRequestID] == nil || p[constants.FieldRequestedRSN] != "Bane" {
		t.Fatalf("request id or rsn wrong: %v", p)
	}
	if p[constants.FieldRequestingName] != "OSRS Clans" {
		t.Fatalf("the verify request dropped its requesting name: %v", p)
	}
	if p[constants.FieldExpiresAt] == nil {
		t.Fatalf("no expiry on a verify request: %v", p)
	}
}

func TestClaimConsentRequestCarriesEveryField(t *testing.T) {
	p := payloadOf(t, wire(t, ClaimConsentRequest(2, "OSRS Clans", "Bane", "Varietyz", 1700000000000)))
	for _, field := range []string{
		constants.FieldRequestID,
		constants.FieldRequestingName,
		constants.FieldRequestedRSN,
		constants.FieldRequestedClan,
		constants.FieldExpiresAt,
	} {
		if p[field] == nil {
			t.Fatalf("claim request missing %s: %v", field, p)
		}
	}
}

func TestConsumerTextIsNeutralizedForTheBanner(t *testing.T) {
	p := payloadOf(t, wire(t, ClaimConsentRequest(1, "<b>Evil</b> & co", "Bane\x00\x1b", "Varietyz", 1)))
	name, _ := p[constants.FieldRequestingName].(string)
	if strings.ContainsAny(name, "<>&") {
		t.Fatalf("the requesting name still carries banner markup: %q", name)
	}
	rsn, _ := p[constants.FieldRequestedRSN].(string)
	if strings.ContainsAny(rsn, "<>&") || strings.ContainsRune(rsn, 0) {
		t.Fatalf("the requested rsn still carries markup or control chars: %q", rsn)
	}
}

func TestCancelsCarryOnlyTheRequestID(t *testing.T) {
	for _, f := range []types.Frame{RSNVerifyCancelled(1), ClaimConsentCancelled(2)} {
		p := payloadOf(t, wire(t, f))
		if p[constants.FieldRequestID] == nil {
			t.Fatalf("a cancel dropped its request id: %v", p)
		}
	}
}

func TestEveryBuilderEmitsAConsumerCommand(t *testing.T) {
	frames := []types.Frame{
		Broadcast("m"),
		ClanReminder("r", "c"),
		ClanConfigRequest(),
		ClanConfigPush(json.RawMessage(`{}`)),
		RSNVerifyRequest(1, "n", "rsn", 1),
		RSNVerifyCancelled(1),
		ClaimConsentRequest(1, "n", "rsn", "c", 1),
		ClaimConsentCancelled(1),
	}
	for _, f := range frames {
		if !constants.IsConsumerCommand(f.Type) {
			t.Fatalf("builder emitted %q, which is not a consumer command", f.Type)
		}
	}
}
