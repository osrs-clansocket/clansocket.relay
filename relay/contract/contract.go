package contract

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
)

//go:embed wire-contract.generated.md
var wireContract []byte

//go:embed plugin-wire.generated.json
var pluginWire []byte

func Hash() string {
	sum := sha256.Sum256(wireContract)
	return hex.EncodeToString(sum[:])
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
