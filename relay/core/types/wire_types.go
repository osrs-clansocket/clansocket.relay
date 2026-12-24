package types

type WireMessage struct {
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

type Wire struct {
	Source          string        `json:"source"`
	ProtocolVersion int           `json:"protocolVersion"`
	Sends           []WireMessage `json:"sends"`
	Events          []WireMessage `json:"events"`
	Receives        []string      `json:"receives"`
	FieldNames      []string      `json:"fieldNames"`
}
