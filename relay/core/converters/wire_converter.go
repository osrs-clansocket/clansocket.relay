package converters

import (
	"encoding/json"

	"relay/core/types"
)

func EncodeWire(w types.Wire) ([]byte, error) {
	out, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func WireWithoutSource(data []byte) []byte {
	var w types.Wire
	if json.Unmarshal(data, &w) != nil {
		return data
	}
	w.Source = ""
	out, _ := json.Marshal(w)
	return out
}
