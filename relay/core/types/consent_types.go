package types

import "encoding/json"

type Confirmer struct {
	RSN       string
	ClanRank  string
	ClanProof json.RawMessage
}
