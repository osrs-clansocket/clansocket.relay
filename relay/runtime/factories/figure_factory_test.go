package factories

import (
	"crypto/ed25519"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/listeners"
)

func TestRelayFactsReportTheConfiguredLimits(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	ingest := listeners.SocketConfig{
		Freshness: 601 * time.Second, UnauthedBurst: 31, UnauthedRefill: 11, AuthedBurst: 501, AuthedRefill: 201,
		SocketsPerHash: 7, ReadLimit: 1001, IdentityTimeout: 32 * time.Second, PingInterval: 33 * time.Second, PongTimeout: 12 * time.Second,
	}
	stream := listeners.ConsumerConfig{
		Buffer: 257, ReadLimit: 1002, AuthTimeout: 6 * time.Second, PingInterval: 34 * time.Second, PongTimeout: 13 * time.Second,
	}
	facts := RelayFacts(time.UnixMilli(42), policies.NewGrantAuthority(priv), ingest, stream)

	if facts.StartedAtMs != 42 || facts.ContractSha256 != declarations.Hash() || len(facts.SigningKeyFingerprint) != 2*constants.FingerprintSize {
		t.Fatalf("the relay facts read %+v", facts)
	}
	want := types.Limits{
		IdentityFreshnessSeconds: 601, UnauthedBurst: 31, UnauthedRefillPerSecond: 11, AuthedBurst: 501, AuthedRefillPerSecond: 201,
		SocketsPerAccount: 7, PluginFrameBytesMax: 1001, IdentityTimeoutSeconds: 32, PluginPingIntervalSeconds: 33, PluginPongTimeoutSeconds: 12,
		StreamBufferEvents: 257, StreamFrameBytesMax: 1002, StreamAuthTimeoutSeconds: 6, StreamPingIntervalSeconds: 34, StreamPongTimeoutSeconds: 13,
		ConsentWaitSeconds: 60, ConsentBurst: 5, ConsentRefillPerSecond: 0.1, UpgradeBurst: 20, UpgradeRefillPerSecond: 1.0 / 3,
		PromptBurst: 3, PromptRefillPerSecond: 1.0 / 30, DataRequestSecondsMax: 300, DataRequestBytesMax: 4194304,
	}
	if facts.Limits != want {
		t.Fatalf("the limits read %+v, want %+v", facts.Limits, want)
	}
}
