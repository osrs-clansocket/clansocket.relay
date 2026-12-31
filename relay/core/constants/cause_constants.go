package constants

type Cause string

const (
	CauseClientClosed      Cause = "client_closed"
	CauseConnectionLost    Cause = "connection_lost"
	CausePongTimeout       Cause = "pong_timeout"
	CauseIdentityTimeout   Cause = "identity_timeout"
	CauseProtocolMismatch  Cause = "protocol_mismatch"
	CauseAccountChanged    Cause = "account_changed"
	CauseUnauthedFlood     Cause = "unauthed_flood"
	CauseReidentifyIgnored Cause = "reidentify_ignored"
	CauseLoggedOutFlood    Cause = "logged_out_flood"
	CauseReplaced          Cause = "replaced"
)

const (
	CauseAuthFailed   Cause = "auth_failed"
	CauseAuthTimeout  Cause = "auth_timeout"
	CauseGrantRevoked Cause = "grant_revoked"
	CauseGrantExpired Cause = "grant_expired"
)
