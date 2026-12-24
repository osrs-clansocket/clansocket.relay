package declarations

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
)

//go:embed protocol.declaration.md
var wireContract []byte

//go:embed wire.declaration.json
var pluginWire []byte

//go:embed field.declaration.json
var eventFields []byte

func Hash() string {
	sum := sha256.Sum256(wireContract)
	return hex.EncodeToString(sum[:])
}

func Contract() []byte {
	return wireContract
}

func Wire() []byte {
	return pluginWire
}

func Fields() []byte {
	return eventFields
}

func EventTypes() ([]string, error) {
	var wire struct {
		Events []struct {
			Type string `json:"type"`
		} `json:"events"`
	}
	if err := json.Unmarshal(pluginWire, &wire); err != nil {
		return nil, err
	}
	types := make([]string, len(wire.Events))
	for i, e := range wire.Events {
		types[i] = e.Type
	}
	return types, nil
}
