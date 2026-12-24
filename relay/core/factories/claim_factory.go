package factories

import (
	"encoding/json"

	"relay/core/constants"
	"relay/core/types"
)

func ClaimAnswer(grant string, confirmer types.Confirmer) map[string]any {
	proof := confirmer.ClanProof
	if len(proof) == 0 {
		proof = json.RawMessage("null")
	}
	return map[string]any{
		constants.FieldGrant: grant,
		constants.FieldConfirmedBy: map[string]any{
			constants.FieldRSN:      confirmer.RSN,
			constants.FieldClanRank: confirmer.ClanRank,
		},
		constants.FieldClanProof: proof,
	}
}
