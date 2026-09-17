package types

import "encoding/json"

type Envelope struct {
	Seq    int64   `json:"seq"`
	Tick   int64   `json:"tick"`
	Events []Event `json:"events"`
}

type Event struct {
	Type      string          `json:"type"`
	DedupHash string          `json:"dedupHash,omitempty"`
	Fields    json.RawMessage `json:"-"`
}

type Frame struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type Identity struct {
	AccountHash string `json:"accountHash"`
	RSN         string `json:"rsn"`
	ClanName    string `json:"clanName"`
	LoggedIn    bool   `json:"loggedIn"`
	ObservedAt  int64  `json:"observedAt"`
}

type Tagged struct {
	ClanID      string
	AccountHash string
	EventType   string
	ReceivedAt  int64
	Body        json.RawMessage
}
