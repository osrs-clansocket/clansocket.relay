package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/types"
)

func TestGeneratedContractIsNotStale(t *testing.T) {
	path := filepath.Join("..", "..", relativePath)
	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the generated contract is missing (%v); run `go run ./cmd/contractgen`", err)
	}
	if string(committed) != render() {
		t.Fatalf("the generated contract is stale; run `go run ./cmd/contractgen` and commit %s", relativePath)
	}
}

func TestEveryConsumerCommandIsDocumented(t *testing.T) {
	documented := make(map[string]bool)
	for _, c := range commandSpecs() {
		documented[c.Type] = true
	}
	for command := range constants.ConsumerCommands {
		if !documented[command] {
			t.Fatalf("consumer command %q is not documented in the wire contract", command)
		}
	}
}

func TestCommandSpecsMatchTheFactory(t *testing.T) {
	built := map[string]types.Frame{
		constants.TypeBroadcast:       factories.Broadcast("hi"),
		constants.TypeClanReminder:    factories.ClanReminder("reason", "clan"),
		constants.TypeRSNVerifyReq:    factories.RSNVerifyRequest(1, "name", "rsn", 2),
		constants.TypeRSNVerifyCancel: factories.RSNVerifyCancelled(1),
		constants.TypeClaimReq:        factories.ClaimConsentRequest(1, "name", "rsn", "clan", 2),
		constants.TypeClaimCancel:     factories.ClaimConsentCancelled(1),
	}

	for _, c := range commandSpecs() {
		if c.Fields == nil {
			continue
		}
		frame, ok := built[c.Type]
		if !ok {
			t.Fatalf("command %q declares fields but has no factory sample in this test", c.Type)
		}
		got := payloadKeys(t, frame)
		want := append([]string(nil), c.Fields...)
		sort.Strings(got)
		sort.Strings(want)
		if !equal(got, want) {
			t.Fatalf("command %q factory emits %v, the contract declares %v", c.Type, got, want)
		}
	}
}

func payloadKeys(t *testing.T, frame types.Frame) []string {
	t.Helper()
	if len(frame.Payload) == 0 {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(frame.Payload, &fields); err != nil {
		t.Fatalf("the command payload is not an object: %v", err)
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	return keys
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
