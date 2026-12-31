package constants

import "time"

const (
	TypePlayerConsentRequest   = "player_consent_request"
	TypePlayerConsentCancelled = "player_consent_cancelled"
	TypePlayerConsentResponse  = "player_consent_response"
	TypePlayerGrant            = "player_grant"
	TypePlayerGrants           = "player_grants"
)

const (
	FieldGrantID  = "grantId"
	FieldGrantIDs = "grantIds"
)

const ReasonGrantListTooLarge = "grant list too large"

const (
	PlayerGrantsMax    = 32
	PlayerGrantIDBytes = 43
)

const PlayerStateInterval = time.Minute

const PlayerGrantPluginVersion = "1.2.0"

var clanEvents = map[string]bool{
	"chat":                 true,
	"clan_roster":          true,
	"clan_titles_snapshot": true,
}

func IsClanEvent(eventType string) bool {
	return clanEvents[eventType]
}
