package types

import (
	"encoding/json"
	"errors"
)

const (
	fieldType           = "type"
	fieldHash           = "hash"
	fieldContainerLabel = "containerLabel"
)

type Envelope struct {
	Seq    int64   `json:"seq"`
	Tick   int64   `json:"tick"`
	Events []Event `json:"events"`
}

type Event struct {
	Type           string          `json:"type"`
	Hash           string          `json:"hash,omitempty"`
	ContainerLabel string          `json:"containerLabel,omitempty"`
	Fields         json.RawMessage `json:"-"`
}

func (e *Event) UnmarshalJSON(data []byte) error {
	var head map[string]json.RawMessage
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	e.Type = stringField(head, fieldType)
	e.Hash = stringField(head, fieldHash)
	e.ContainerLabel = stringField(head, fieldContainerLabel)
	e.Fields = append(json.RawMessage(nil), data...)
	return nil
}

func (e Event) SnapshotKey() string {
	return e.Type + ":" + e.ContainerLabel
}

func stringField(fields map[string]json.RawMessage, name string) string {
	var s string
	if raw, ok := fields[name]; ok && json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

type Frame struct {
	Type   string                     `json:"type"`
	Fields map[string]json.RawMessage `json:"-"`
}

func (f Frame) MarshalJSON() ([]byte, error) {
	flat := make(map[string]json.RawMessage, len(f.Fields)+1)
	for name, value := range f.Fields {
		flat[name] = value
	}
	typeValue, err := json.Marshal(f.Type)
	if err != nil {
		return nil, err
	}
	flat[fieldType] = typeValue
	return json.Marshal(flat)
}

func (f *Frame) UnmarshalJSON(data []byte) error {
	var flat map[string]json.RawMessage
	if err := json.Unmarshal(data, &flat); err != nil {
		return err
	}
	f.Type = stringField(flat, fieldType)
	if f.Type == "" {
		return errors.New("a frame carries a type")
	}
	delete(flat, fieldType)
	f.Fields = flat
	return nil
}

func (f Frame) Field(name string) json.RawMessage {
	return f.Fields[name]
}

type Identity struct {
	AccountHash string `json:"accountHash"`
	RSN         string `json:"rsn"`
	ClanName    string `json:"clanName"`
	ClanRank      string `json:"clanRank"`
	PluginVersion string `json:"pluginVersion"`
	LoggedIn      bool   `json:"loggedIn"`
	ObservedAt  int64  `json:"observedAt"`
}

type Tagged struct {
	ClanID      string          `json:"clanId"`
	AccountHash string          `json:"accountHash"`
	EventType   string          `json:"eventType"`
	ReceivedAt  int64           `json:"receivedAt"`
	Body        json.RawMessage `json:"body"`
}
