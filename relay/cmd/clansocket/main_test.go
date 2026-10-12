package main

import (
	"crypto/ed25519"
	"runtime/debug"
	"testing"
	"time"

	"clansocket-go-app/contract"
	deliverylisteners "clansocket-go-app/internal/delivery/listeners"
	"clansocket-go-app/internal/identity/policies"
	"clansocket-go-app/internal/ingest/listeners"
)

func TestBuildFactsReadTheRevisionAndMarkLocalChanges(t *testing.T) {
	release, commit, builtAt := vcsFacts("1.2.3", []debug.BuildSetting{
		{Key: vcsRevision, Value: "abc123"},
		{Key: vcsTime, Value: "2026-10-12T19:22:41Z"},
		{Key: vcsModified, Value: "true"},
	})
	if release != "1.2.3" || commit != "abc123"+modifiedSuffix || builtAt != "2026-10-12T19:22:41Z" {
		t.Fatalf("the build facts read %q %q %q", release, commit, builtAt)
	}

	_, clean, _ := vcsFacts("1.2.3", []debug.BuildSetting{{Key: vcsRevision, Value: "abc123"}, {Key: vcsModified, Value: "false"}})
	if clean != "abc123" {
		t.Fatalf("a clean build reads commit %q, want abc123", clean)
	}
}

func TestRelayFactsReportTheConfiguredLimits(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	ingest := listeners.Config{SocketsPerHash: 2, ReadLimit: 1 << 20, IdentityTimeout: 30 * time.Second}
	stream := deliverylisteners.Config{Buffer: 256, AuthTimeout: 5 * time.Second}
	facts := relayFacts(time.UnixMilli(42), policies.NewGrantAuthority(priv), ingest, stream)

	if facts.StartedAtMs != 42 || facts.ContractSha256 != contract.Hash() || len(facts.SigningKeyFingerprint) != 2*fingerprintSize {
		t.Fatalf("the relay facts read %+v", facts)
	}
	if facts.Limits.SocketsPerAccount != 2 || facts.Limits.PluginFrameBytesMax != 1<<20 || facts.Limits.StreamBufferEvents != 256 || facts.Limits.IdentityTimeoutSeconds != 30 {
		t.Fatalf("the limits read %+v", facts.Limits)
	}
}
