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
	TypeAuth        = "auth"
	TypeChallenge   = "challenge"
	TypeProof       = "proof"
	TypeAuthOK      = "auth_ok"
	TypeAuthFail    = "auth_fail"
	TypeEvent       = "event"
	TypeSubscribe   = "subscribe"
	TypeUnsubscribe = "unsubscribe"
	TypePing        = "ping"
	TypePong        = "pong"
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
	FieldGrant          = "grant"
	FieldNonce          = "nonce"
	FieldSignature      = "signature"
	FieldEvent          = "event"
	FieldID             = "id"
	FieldData           = "data"
	FieldEvents         = "events"
	FieldTimestamp      = "ts"
	FieldConsumerKey    = "consumerKey"
	FieldDelivered      = "delivered"
)

const (
	HeaderGrant     = "X-ClanSocket-Grant"
	HeaderTimestamp = "X-ClanSocket-Timestamp"
	HeaderSignature = "X-ClanSocket-Signature"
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
