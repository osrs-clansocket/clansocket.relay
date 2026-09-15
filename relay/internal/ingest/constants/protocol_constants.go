// Package constants carries the wire vocabulary the RuneLite plugin speaks.
//
// Every value here mirrors a field in the plugin's ClanSocketConstants.java.
// The plugin is frozen, so this file is a copy of a contract we do not own:
// changing a string here does not change the plugin, it desynchronises from it.
package constants

// Envelope fields present on every frame in both directions.
const (
	FieldType    = "type"
	FieldPayload = "payload"
)

// Frame types the server sends to the plugin. This is the complete set the
// plugin's SocketCallback.dispatch dispatches on; anything else is ignored by
// the client, silently.
const (
	TypeWelcome         = "welcome"
	TypeIdentityOK      = "identity_ok"
	TypeReidentify      = "reidentify"
	TypeClanReminder    = "clan_reminder"
	TypeBroadcast       = "broadcast"
	TypeClanConfigPush  = "clan_config_push"
	TypeClanConfigReq   = "clan_config_request"
	TypeRSNVerifyReq    = "rsn_verify_request"
	TypeRSNVerifyCancel = "rsn_verify_cancelled"
	TypeClaimReq        = "claim_consent_request"
	TypeClaimCancel     = "claim_consent_cancelled"
)

// Frame types the plugin sends back in answer to a prompt.
const (
	TypeRSNVerifyResponse = "rsn_verify_response"
	TypeClaimResponse     = "claim_consent_response"
)

// Fields carried by the server-to-plugin frames above.
const (
	FieldSessionID      = "sessionId"
	FieldClanName       = "clanName"
	FieldReason         = "reason"
	FieldRequestID      = "requestId"
	FieldRequestingName = "requestingDisplayName"
	FieldRequestedRSN   = "requestedRsn"
	FieldRequestedClan  = "requestedClanName"
	FieldExpiresAt      = "expiresAt"
	FieldMessage        = "message"
)

// ConsumerCommands is the closed set a consumer may cause us to send. Session
// control — welcome, identity_ok, reidentify — is ours and is deliberately
// absent: a consumer that could force a reidentify could disrupt a player's
// session for reasons the player cannot see.
//
// Widening this set does not widen what the plugin accepts. A command absent
// from the frozen client is a plugin release, never an API addition.
var ConsumerCommands = map[string]bool{
	TypeBroadcast:       true,
	TypeClanConfigPush:  true,
	TypeClanConfigReq:   true,
	TypeClanReminder:    true,
	TypeRSNVerifyReq:    true,
	TypeRSNVerifyCancel: true,
	TypeClaimReq:        true,
	TypeClaimCancel:     true,
}

// IsConsumerCommand reports whether a consumer is permitted to send frameType.
func IsConsumerCommand(frameType string) bool {
	return ConsumerCommands[frameType]
}
