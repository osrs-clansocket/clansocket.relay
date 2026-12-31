package factories

import (
	"relay/core/constants"
	"relay/core/types"
)

func PlayerConsentRequest(requestID int64, requestingName, requestedRSN string, expiresAt int64) types.Frame {
	return frame(constants.TypePlayerConsentRequest, map[string]any{
		constants.FieldRequestID:      requestID,
		constants.FieldRequestingName: sanitizeDisplay(requestingName),
		constants.FieldRequestedRSN:   sanitizeDisplay(requestedRSN),
		constants.FieldExpiresAt:      expiresAt,
	})
}

func PlayerConsentCancelled(requestID int64) types.Frame {
	return frame(constants.TypePlayerConsentCancelled, map[string]any{
		constants.FieldRequestID: requestID,
	})
}

func PlayerGrant(granted types.PlayerGrant) types.Frame {
	return frame(constants.TypePlayerGrant, map[string]any{
		constants.FieldGrantID:        granted.ID,
		constants.FieldRequestingName: sanitizeDisplay(granted.RequestingName),
		constants.FieldExpiresAt:      granted.ExpiresAt,
	})
}

func PlayerClaimAnswer(grant string, confirmer types.Confirmer) map[string]any {
	return map[string]any{
		constants.FieldGrant:       grant,
		constants.FieldRSN:         confirmer.RSN,
		constants.FieldAccountHash: confirmer.AccountHash,
	}
}
