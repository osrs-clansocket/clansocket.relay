package extractors

import (
	"maps"
	"slices"

	"relay/core/types"
)

func record(target map[string]map[string]bool, messageType string, fields []string) {
	if target[messageType] == nil {
		target[messageType] = map[string]bool{}
	}
	for _, f := range fields {
		target[messageType][f] = true
	}
}

func messages(by map[string]map[string]bool) []types.WireMessage {
	out := make([]types.WireMessage, 0, len(by))
	for _, t := range slices.Sorted(maps.Keys(by)) {
		out = append(out, types.WireMessage{Type: t, Fields: slices.AppendSeq(make([]string, 0, len(by[t])), maps.Keys(by[t]))})
		slices.Sort(out[len(out)-1].Fields)
	}
	return out
}
