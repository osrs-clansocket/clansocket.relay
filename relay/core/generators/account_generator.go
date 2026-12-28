package generators

import (
	"relay/core/constants"
	"relay/core/types"
)

func PlayerEndpoints() []types.Endpoint {
	return []types.Endpoint{
		{Method: "POST", Path: "POST /v1/players/claim", Auth: "in-game consent of the player with that name, any clan or none", Request: "{consumerKey, requestingName, requestedRsn}", Response: "{data:{grant, rsn, accountHash}} · 409 · 426 · 429 · 504"},
		{Method: "WS", Path: "GET /v1/players/{accountHash}/stream", Auth: "the player's grant + possession proof, refused once revoked", Request: "as on a clan's stream", Response: "as on a clan's stream, with this player's events alone. Clan chat, the roster and the rank titles stay out, and the stream is silent once the player ends the approval"},
		{Method: "POST", Path: "POST /v1/players/{accountHash}/commands", Auth: "the player's grant + request signature", Request: "{type: " + constants.TypeBroadcast + ", payload}", Response: "{data:{delivered}}"},
		{Method: "POST", Path: "POST /v1/players/{accountHash}/revoke", Auth: "the player's grant + request signature", Request: "{}", Response: "{data:{revoked, closed}}"},
		{Method: "POST", Path: "POST /v1/players/{accountHash}/data-requests", Auth: "the player's grant + request signature, then the player's in-game consent", Request: "as for a clan, with the `accountHash` of the path", Response: "as for a clan"},
	}
}

func PlayerStatusRows() []types.StatusRow {
	const claim, stream, signed, data = "POST /v1/players/claim", "GET /v1/players/{accountHash}/stream", "POST /v1/players/{accountHash}/commands, /revoke", "POST /v1/players/{accountHash}/data-requests"
	return []types.StatusRow{
		{Route: claim, Code: "200", Meaning: "the player confirmed in game"},
		{Route: claim, Code: "400", Meaning: "a body that is not JSON, or a missing or malformed field"},
		{Route: claim, Code: "409", Meaning: "no player with that name is online with the plugin"},
		{Route: claim, Code: "426", Meaning: "the player's plugin is older than " + constants.PlayerGrantPluginVersion},
		{Route: claim, Code: "429", Meaning: "too many prompts for this name in a short time"},
		{Route: claim, Code: "504", Meaning: "the player did not confirm in time; a rejected prompt also ends here"},
		{Route: stream, Code: "400", Meaning: "an empty account hash, before the upgrade"},
		{Route: signed, Code: "200", Meaning: "accepted; `delivered` is 0 once the player ended the approval"},
		{Route: signed, Code: "400", Meaning: "a body the route does not accept, or a command only a clan's grant may send"},
		{Route: signed, Code: "401", Meaning: "the grant is invalid, expired, revoked or for another player; the timestamp is out of range; or the signature does not verify"},
		{Route: data, Code: "409", Meaning: "`{reason: not_connected}`: the player is offline or ended the approval. The other answers are those of a clan's data request"},
	}
}
