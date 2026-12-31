package rules

import (
	"encoding/json"
	"sort"

	"relay/core/constants"
	"relay/core/types"
)

func IdentityFirst(events []types.Event) []types.Event {
	ordered := append([]types.Event(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Type == constants.TypeIdentity && ordered[j].Type != constants.TypeIdentity
	})
	return ordered
}

func EventTypeOf(event json.RawMessage) (string, bool) {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(event, &head) != nil || head.Type == "" {
		return "", false
	}
	return head.Type, true
}
