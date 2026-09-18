package constants

const (
	FieldType    = "type"
	FieldPayload = "payload"
)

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

const (
	TypeRSNVerifyResponse = "rsn_verify_response"
	TypeClaimResponse     = "claim_consent_response"
	TypeIdentity          = "identity"
	TypeLoginState        = "login_state"
)

const (
	StateLoggedIn    = "LOGGED_IN"
	StateLoginScreen = "LOGIN_SCREEN"
)

const (
	ActionConfirm = "confirm"
	ActionReject  = "reject"
)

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
	FieldRSN            = "rsn"
	FieldAccountHash    = "accountHash"
	FieldState          = "state"
)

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

func IsConsumerCommand(frameType string) bool {
	return ConsumerCommands[frameType]
}
