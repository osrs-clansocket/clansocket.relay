package types

type WireMessage struct {
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

type WireSwitch struct {
	Name    string   `json:"name"`
	Key     string   `json:"key"`
	Hidden  bool     `json:"hidden"`
	Compact bool     `json:"compact"`
	Events  []string `json:"events"`
}

type Wire struct {
	Source          string        `json:"source"`
	ProtocolVersion int           `json:"protocolVersion"`
	Sends           []WireMessage `json:"sends"`
	Events          []WireMessage `json:"events"`
	Receives        []string      `json:"receives"`
	FieldNames      []string      `json:"fieldNames"`
	Switches        []WireSwitch  `json:"switches"`
}
