package factories

import (
	"encoding/json"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/types"
)

func Welcome(sessionID string) types.Frame {
	return frame(constants.TypeWelcome, map[string]any{
		constants.FieldSessionID: sessionID,
	})
}

func IdentityOK() types.Frame {
	return types.Frame{Type: constants.TypeIdentityOK}
}

func Reidentify() types.Frame {
	return types.Frame{Type: constants.TypeReidentify}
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

func ClanConfigRequest() types.Frame {
	return types.Frame{Type: constants.TypeClanConfigReq}
}

func ClanConfigPush(payload json.RawMessage) types.Frame {
	return types.Frame{Type: constants.TypeClanConfigPush, Payload: payload}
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

func sanitizeDisplay(s string) string {
	const maxRunes = 64
	out := make([]rune, 0, maxRunes)
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '<' || r == '>' || r == '&' {
			continue
		}
		out = append(out, r)
		if len(out) >= maxRunes {
			break
		}
	}
	return string(out)
}

func frame(frameType string, payload map[string]any) types.Frame {
	body, err := json.Marshal(payload)
	if err != nil {
		return types.Frame{Type: frameType}
	}
	return types.Frame{Type: frameType, Payload: body}
}
