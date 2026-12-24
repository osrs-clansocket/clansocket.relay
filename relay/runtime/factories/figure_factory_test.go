package factories

import (
	"crypto/ed25519"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/policies"
	"relay/runtime/listeners"
)

func TestRelayFactsReportTheConfiguredLimits(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	ingest := listeners.SocketConfig{SocketsPerHash: 2, ReadLimit: 1 << 20, IdentityTimeout: 30 * time.Second}
	stream := listeners.ConsumerConfig{Buffer: 256, AuthTimeout: 5 * time.Second}
	facts := RelayFacts(time.UnixMilli(42), policies.NewGrantAuthority(priv), ingest, stream)

	if facts.StartedAtMs != 42 || facts.ContractSha256 != declarations.Hash() || len(facts.SigningKeyFingerprint) != 2*constants.FingerprintSize {
		t.Fatalf("the relay facts read %+v", facts)
	}
	if facts.Limits.SocketsPerAccount != 2 || facts.Limits.PluginFrameBytesMax != 1<<20 || facts.Limits.StreamBufferEvents != 256 || facts.Limits.IdentityTimeoutSeconds != 30 {
		t.Fatalf("the limits read %+v", facts.Limits)
	}
}
