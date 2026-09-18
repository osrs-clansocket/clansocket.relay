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

func (e *Event) UnmarshalJSON(data []byte) error {
	var head struct {
		Type      string `json:"type"`
		DedupHash string `json:"dedupHash"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	e.Type = head.Type
	e.DedupHash = head.DedupHash
	e.Fields = append(json.RawMessage(nil), data...)
	return nil
}

type Frame struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type Identity struct {
	AccountHash string `json:"accountHash"`
	RSN         string `json:"rsn"`
	ClanName    string `json:"clanName"`
	ClanRank    string `json:"clanRank"`
	LoggedIn    bool   `json:"loggedIn"`
	ObservedAt  int64  `json:"observedAt"`
}

type Tagged struct {
	ClanID      string          `json:"clanId"`
	AccountHash string          `json:"accountHash"`
	EventType   string          `json:"eventType"`
	ReceivedAt  int64           `json:"receivedAt"`
	Body        json.RawMessage `json:"body"`
}
