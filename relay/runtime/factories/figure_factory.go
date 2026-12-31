package factories

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"runtime"
	"time"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/policies"
	"relay/core/types"
	"relay/runtime/listeners"
)

func RelayFacts(started time.Time, authority *policies.GrantAuthority, ingest listeners.SocketConfig, stream listeners.ConsumerConfig) types.RelayFacts {
	key := authority.PublicKey()
	sum := sha256.Sum256(key)
	return types.RelayFacts{
		GoVersion:             runtime.Version(),
		ProtocolVersion:       constants.ProtocolVersion,
		ContractSha256:        declarations.Hash(),
		StartedAtMs:           started.UnixMilli(),
		SigningKey:            base64.RawURLEncoding.EncodeToString(key),
		SigningKeyFingerprint: hex.EncodeToString(sum[:constants.FingerprintSize]),
		GrantLifetimeSeconds:  int64(constants.GrantLifetime.Seconds()),
		Limits: types.Limits{
			IdentityFreshnessSeconds:  int64(ingest.Freshness.Seconds()),
			UnauthedBurst:             ingest.UnauthedBurst,
			UnauthedRefillPerSecond:   ingest.UnauthedRefill,
			AuthedBurst:               ingest.AuthedBurst,
			AuthedRefillPerSecond:     ingest.AuthedRefill,
			SocketsPerAccount:         ingest.SocketsPerHash,
			PluginFrameBytesMax:       ingest.ReadLimit,
			StreamFrameBytesMax:       stream.ReadLimit,
			StreamBufferEvents:        stream.Buffer,
			IdentityTimeoutSeconds:    int64(ingest.IdentityTimeout.Seconds()),
			PluginPingIntervalSeconds: int64(ingest.PingInterval.Seconds()),
			PluginPongTimeoutSeconds:  int64(ingest.PongTimeout.Seconds()),
			StreamAuthTimeoutSeconds:  int64(stream.AuthTimeout.Seconds()),
			StreamPingIntervalSeconds: int64(stream.PingInterval.Seconds()),
			StreamPongTimeoutSeconds:  int64(stream.PongTimeout.Seconds()),
			ConsentWaitSeconds:        int64(constants.ConsentWait.Seconds()),
			UpgradeBurst:              constants.UpgradeBurst,
			UpgradeRefillPerSecond:    constants.UpgradeRefill,
			ConsentBurst:              constants.ConsentBurst,
			ConsentRefillPerSecond:    constants.ConsentRefill,
			PromptBurst:               constants.PromptBurst,
			PromptRefillPerSecond:     constants.PromptRefill,
			DataRequestSecondsMax:     constants.DataRequestSecondsMax,
			DataRequestBytesMax:       constants.DataRequestBytesMax,
		},
	}
}
