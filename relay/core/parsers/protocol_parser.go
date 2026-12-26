package parsers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"relay/core/types"
)

var errTrailingText = errors.New("the field declaration holds text after its object")

func ParseWire(data []byte) (types.Wire, error) {
	var w types.Wire
	return w, json.Unmarshal(data, &w)
}

func ParseFields(data []byte) (types.EventDocs, error) {
	var docs types.EventDocs
	strict := json.NewDecoder(bytes.NewReader(data))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&docs); err != nil {
		return docs, err
	}
	if _, err := strict.Token(); !errors.Is(err, io.EOF) {
		return docs, errTrailingText
	}
	return docs, nil
}
