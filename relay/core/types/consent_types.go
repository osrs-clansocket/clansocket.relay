package types

import "encoding/json"

type Confirmer struct {
	RSN         string
	AccountHash string
	ClanRank    string
	ClanProof   json.RawMessage
}

type PlayerGrant struct {
	ID             string
	RequestingName string
	ExpiresAt      int64
}
