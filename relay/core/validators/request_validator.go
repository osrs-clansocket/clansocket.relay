package validators

import "relay/core/constants"

type DataRequestBody struct {
	AccountHash    string   `json:"accountHash"`
	RequestingName string   `json:"requestingName"`
	Requester      string   `json:"requester"`
	Switches       []string `json:"switches"`
	Mode           string   `json:"mode"`
	Seconds        int      `json:"seconds"`
}

func (b DataRequestBody) Valid() bool {
	if b.AccountHash == "" || len(b.Switches) == 0 {
		return false
	}
	if b.Mode != constants.ModeSnapshot && b.Mode != constants.ModeWindow {
		return false
	}
	if b.Seconds < constants.DataRequestSecondsMin || b.Seconds > constants.DataRequestSecondsMax {
		return false
	}
	seen := make(map[string]bool, len(b.Switches))
	for _, s := range b.Switches {
		if seen[s] || !constants.IsStreamSwitch(s) {
			return false
		}
		seen[s] = true
	}
	return true
}
