package endpoints

import (
	"encoding/json"
	"net/http"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/policies"
	"relay/core/rules"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/state"
)

type CommandCounters interface {
	Sent(commandType string, delivered int)
}

type Commands struct {
	authority   *policies.GrantAuthority
	revocations *state.Revocations
	sessions    *registries.Sessions
	counters    CommandCounters
}

func NewCommands(authority *policies.GrantAuthority, revocations *state.Revocations, sessions *registries.Sessions, counters CommandCounters) *Commands {
	return &Commands{authority: authority, revocations: revocations, sessions: sessions, counters: counters}
}

func (c *Commands) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readers.ReadSignedGrantRequest(c.authority, c.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	var cmd struct {
		Type        string          `json:"type"`
		Payload     json.RawMessage `json:"payload"`
		AccountHash string          `json:"accountHash"`
	}
	if json.Unmarshal(req.Body, &cmd) != nil || !constants.IsConsumerCommand(cmd.Type) || rules.IsPlayerKey(req.Key) && !constants.IsPlayerCommand(cmd.Type) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	frame, err := factories.ConsumerCommand(cmd.Type, cmd.Payload)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	delivered := c.sessions.DeliverTo(registries.Address{Key: req.Key, GrantID: req.GrantID, AccountHash: cmd.AccountHash}, frame)
	c.counters.Sent(cmd.Type, delivered)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldDelivered: delivered}})
}
