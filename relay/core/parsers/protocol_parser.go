package parsers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"relay/core/types"
)

var errTrailingText = errors.New("the declaration holds text after its object")

func strict[T any](data []byte) (T, error) {
	var parsed T
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&parsed); err != nil {
		return parsed, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return parsed, errTrailingText
	}
	return parsed, nil
}

func ParseWire(data []byte) (types.Wire, error) {
	var w types.Wire
	return w, json.Unmarshal(data, &w)
}

func ParseFields(data []byte) (types.EventDocs, error) {
	return strict[types.EventDocs](data)
}

func ParseVocabulary(data []byte) (types.Vocabulary, error) {
	return strict[types.Vocabulary](data)
}
