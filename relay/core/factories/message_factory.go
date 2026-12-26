package factories

import (
	"encoding/json"
	"errors"
	"unicode"

	"relay/core/constants"
	"relay/core/types"
)

func Welcome(sessionID string) types.Frame {
	return frame(constants.TypeWelcome, map[string]any{
		constants.FieldSessionID: sessionID,
	})
}

func IdentityOK() types.Frame {
	return types.Frame{Type: constants.TypeIdentityOK}
}

func Ack(seq int64) types.Frame {
	return frame(constants.TypeAck, map[string]any{
		constants.FieldSeq: seq,
	})
}

func Refused(seq int64, reason, resend string) types.Frame {
	return frame(constants.TypeRefused, map[string]any{
		constants.FieldSeq:    seq,
		constants.FieldReason: reason,
		constants.FieldResend: resend,
	})
}

func Reidentify() types.Frame {
	return types.Frame{Type: constants.TypeReidentify}
}

func Error(reason string) types.Frame {
	return frame(constants.TypeError, map[string]any{
		constants.FieldReason: reason,
	})
}

func Broadcast(message string) types.Frame {
	return frame(constants.TypeBroadcast, map[string]any{
		constants.FieldMessage: message,
	})
}

func ClanReminder(reason, clanName string) types.Frame {
	return frame(constants.TypeClanReminder, map[string]any{
		constants.FieldReason:   reason,
		constants.FieldClanName: clanName,
	})
}

func ClanConfigPush(payload json.RawMessage) types.Frame {
	return types.Frame{Type: constants.TypeClanConfigPush, Fields: map[string]json.RawMessage{constants.FieldPayload: payload}}
}

func RSNVerifyRequest(requestID int64, requestingName, requestedRSN string, expiresAt int64) types.Frame {
	return frame(constants.TypeRSNVerifyReq, map[string]any{
		constants.FieldRequestID:      requestID,
		constants.FieldRequestingName: sanitizeDisplay(requestingName),
		constants.FieldRequestedRSN:   sanitizeDisplay(requestedRSN),
		constants.FieldExpiresAt:      expiresAt,
	})
}

func RSNVerifyCancelled(requestID int64) types.Frame {
	return frame(constants.TypeRSNVerifyCancel, map[string]any{
		constants.FieldRequestID: requestID,
	})
}

func ClaimConsentRequest(requestID int64, requestingName, requestedRSN, requestedClan string, expiresAt int64) types.Frame {
	return frame(constants.TypeClaimReq, map[string]any{
		constants.FieldRequestID:      requestID,
		constants.FieldRequestingName: sanitizeDisplay(requestingName),
		constants.FieldRequestedRSN:   sanitizeDisplay(requestedRSN),
		constants.FieldRequestedClan:  requestedClan,
		constants.FieldExpiresAt:      expiresAt,
	})
}

func ClaimConsentCancelled(requestID int64) types.Frame {
	return frame(constants.TypeClaimCancel, map[string]any{
		constants.FieldRequestID: requestID,
	})
}

type DataRequestAsk struct {
	RequestingName string
	Requester      string
	Switches       []string
	Mode           string
	Seconds        int
	ExpiresAt      int64
}

func DataRequest(requestID int64, ask DataRequestAsk) types.Frame {
	return frame(constants.TypeDataRequest, map[string]any{
		constants.FieldRequestID:      requestID,
		constants.FieldRequestingName: sanitizeDisplay(ask.RequestingName),
		constants.FieldRequester:      sanitizeDisplay(ask.Requester),
		constants.FieldSwitches:       ask.Switches,
		constants.FieldMode:           ask.Mode,
		constants.FieldSeconds:        ask.Seconds,
		constants.FieldExpiresAt:      ask.ExpiresAt,
	})
}

func DataRequestCancelled(requestID int64) types.Frame {
	return frame(constants.TypeDataRequestCancelled, map[string]any{
		constants.FieldRequestID: requestID,
	})
}

var ErrCommandShape = errors.New("the command payload does not carry the fields its type declares")

func ConsumerCommand(commandType string, payload json.RawMessage) (types.Frame, error) {
	shape, ok := constants.ConsumerCommands[commandType]
	if !ok {
		return types.Frame{}, ErrCommandShape
	}
	if shape.Wrapped {
		if !isObject(payload) {
			return types.Frame{}, ErrCommandShape
		}
		return types.Frame{Type: commandType, Fields: map[string]json.RawMessage{constants.FieldPayload: payload}}, nil
	}
	var given map[string]json.RawMessage
	if json.Unmarshal(payload, &given) != nil {
		return types.Frame{}, ErrCommandShape
	}
	fields := make(map[string]json.RawMessage, len(shape.Fields))
	for _, name := range shape.Fields {
		var text string
		if json.Unmarshal(given[name], &text) != nil {
			return types.Frame{}, ErrCommandShape
		}
		fields[name] = given[name]
	}
	return types.Frame{Type: commandType, Fields: fields}, nil
}

func isObject(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	return json.Unmarshal(raw, &obj) == nil && obj != nil
}

func sanitizeDisplay(s string) string {
	const maxRunes = 64
	out := make([]rune, 0, maxRunes)
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '<' || r == '>' || r == '&' {
			continue
		}
		out = append(out, r)
		if len(out) >= maxRunes {
			break
		}
	}
	return string(out)
}

func frame(frameType string, values map[string]any) types.Frame {
	fields := make(map[string]json.RawMessage, len(values))
	for name, value := range values {
		raw, err := json.Marshal(value)
		if err != nil {
			continue
		}
		fields[name] = raw
	}
	return types.Frame{Type: frameType, Fields: fields}
}
