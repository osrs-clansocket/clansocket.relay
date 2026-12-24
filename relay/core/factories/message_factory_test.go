package factories

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"relay/core/constants"
	"relay/core/types"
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

func TestBroadcastCarriesTheMessageFlat(t *testing.T) {
	m := wire(t, Broadcast("hello clan"))
	if m[constants.FieldType] != constants.TypeBroadcast || m[constants.FieldMessage] != "hello clan" {
		t.Fatalf("the broadcast reached the wire as %v", m)
	}
}

func TestWelcomeCarriesTheSessionIDFlat(t *testing.T) {
	if m := wire(t, Welcome("s-1")); m[constants.FieldSessionID] != "s-1" {
		t.Fatalf("the welcome reached the wire as %v", m)
	}
}

func TestClanReminderNamesReasonAndClan(t *testing.T) {
	m := wire(t, ClanReminder("not_registered", "Varietyz"))
	if m[constants.FieldReason] != "not_registered" || m[constants.FieldClanName] != "Varietyz" {
		t.Fatalf("reason or clan name wrong: %v", m)
	}
}

func TestClanConfigPushCarriesThePresetAsPayload(t *testing.T) {
	m := wire(t, ClanConfigPush(json.RawMessage(`{"slots":[1,2,3]}`)))
	preset, ok := m[constants.FieldPayload].(map[string]any)
	if m[constants.FieldType] != constants.TypeClanConfigPush || !ok || preset["slots"] == nil {
		t.Fatalf("the preset was not carried as payload: %v", m)
	}
}

func TestClaimConsentRequestCarriesEveryFieldFlat(t *testing.T) {
	m := wire(t, ClaimConsentRequest(2, "OSRS Clans", "Bane", "Varietyz", 1700000000000))
	for _, field := range []string{
		constants.FieldRequestID,
		constants.FieldRequestingName,
		constants.FieldRequestedRSN,
		constants.FieldRequestedClan,
		constants.FieldExpiresAt,
	} {
		if m[field] == nil {
			t.Fatalf("claim request missing %s: %v", field, m)
		}
	}
}

func TestConsumerTextIsNeutralizedForTheBanner(t *testing.T) {
	m := wire(t, ClaimConsentRequest(1, "<b>Evil</b> & co", "Bane\x00\x1b", "Varietyz", 1))
	name, _ := m[constants.FieldRequestingName].(string)
	rsn, _ := m[constants.FieldRequestedRSN].(string)
	if strings.ContainsAny(name, "<>&") || strings.ContainsAny(rsn, "<>&") || strings.ContainsRune(rsn, 0) {
		t.Fatalf("banner text still carries markup or control characters: %q, %q", name, rsn)
	}
}

func TestBannerTextLosesDirectionAndInvisibleSigns(t *testing.T) {
	planted := map[string]rune{
		"right-to-left override": '\u202e',
		"left-to-right isolate":  '\u2066',
		"zero width space":       '\u200b',
		"zero width joiner":      '\u200d',
		"byte order mark":        '\ufeff',
		"c1 control":             '\u0085',
	}
	for kind, sign := range planted {
		got := sanitizeDisplay("Ba" + string(sign) + "ne")
		if got != "Bane" {
			t.Fatalf("the %s stayed in banner text: %q", kind, got)
		}
	}
	if got := sanitizeDisplay("Zoë Ångström"); got != "Zoë Ångström" {
		t.Fatalf("visible letters left banner text: %q", got)
	}
}

func TestConsumerCommandCopiesOnlyItsDeclaredFields(t *testing.T) {
	f, err := ConsumerCommand(constants.TypeBroadcast, json.RawMessage(`{"message":"hi","extra":"dropped"}`))
	if err != nil {
		t.Fatalf("a valid broadcast was refused: %v", err)
	}
	m := wire(t, f)
	if m[constants.FieldMessage] != "hi" || m["extra"] != nil {
		t.Fatalf("the broadcast command reached the wire as %v", m)
	}
}

func TestConsumerCommandWrapsTheConfigPreset(t *testing.T) {
	f, err := ConsumerCommand(constants.TypeClanConfigPush, json.RawMessage(`{"version":1,"values":{}}`))
	if err != nil {
		t.Fatalf("a valid config push was refused: %v", err)
	}
	if _, ok := wire(t, f)[constants.FieldPayload].(map[string]any); !ok {
		t.Fatalf("the config push did not carry its preset as payload")
	}
}

func TestConsumerCommandRefusesAMissingField(t *testing.T) {
	for commandType, payload := range map[string]string{
		constants.TypeBroadcast:      `{}`,
		constants.TypeClanReminder:   `{"reason":"not_member"}`,
		constants.TypeClanConfigPush: `"not an object"`,
		constants.TypeClaimReq:       `{}`,
	} {
		if _, err := ConsumerCommand(commandType, json.RawMessage(payload)); !errors.Is(err, ErrCommandShape) {
			t.Errorf("%s with %s was accepted", commandType, payload)
		}
	}
}
