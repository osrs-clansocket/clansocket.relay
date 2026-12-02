package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"clansocket-go-app/contract"
	deliverycounters "clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/emitters"
	deliverylisteners "clansocket-go-app/internal/delivery/listeners"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/delivery/reporters"
	deliverytypes "clansocket-go-app/internal/delivery/types"
	"clansocket-go-app/internal/identity/coordinators"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/listeners"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/web"
)

var version = "dev"

const (
	grantLifetime   = 180 * 24 * time.Hour
	consentWait     = 60 * time.Second
	consentBurst    = 5
	consentRefill   = 0.1
	upgradeBurst    = 20
	upgradeRefill   = 20.0 / 60.0
	limiterIdle     = 10 * time.Minute
	statsBurst      = 30
	statsRefill     = 1
	statsInterval   = time.Second
	statsReaders    = 256
	statsKeepalive  = 30 * time.Second
	vcsRevision     = "vcs.revision"
	vcsTime         = "vcs.time"
	vcsModified     = "vcs.modified"
	modifiedSuffix  = "+modified"
	fingerprintSize = 16
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	started := time.Now()

	addr, err := requireEnv("CLANSOCKET_ADDR")
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	seed, err := requireEnv("CLANSOCKET_SIGNING_SEED")
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}
	authority, err := policies.GrantAuthorityFromSeed(seed)
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	eventTypes, err := contract.EventTypes()
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	trustForwarded := os.Getenv("CLANSOCKET_BEHIND_PROXY") == "1"
	ingestConfig := listeners.Config{
		Freshness:       10 * time.Minute,
		UnauthedBurst:   30,
		UnauthedRefill:  10,
		AuthedBurst:     500,
		AuthedRefill:    200,
		SocketsPerHash:  2,
		ReadLimit:       1 << 20,
		IdentityTimeout: 30 * time.Second,
		PingInterval:    30 * time.Second,
		PongTimeout:     10 * time.Second,
		UpgradeLimiter:  throttling.NewKeyedLimiter(upgradeBurst, upgradeRefill, limiterIdle),
		TrustForwarded:  trustForwarded,
	}
	streamConfig := deliverylisteners.Config{
		Buffer:       256,
		ReadLimit:    1 << 16,
		AuthTimeout:  5 * time.Second,
		PingInterval: 30 * time.Second,
		PongTimeout:  10 * time.Second,
	}

	pulse := counters.NewPulse()
	batches := counters.NewBatch(pulse, append(eventTypes, constants.TypeClanConfigReq))
	sockets := counters.NewSocket(pulse)
	streams := deliverycounters.NewSubscriber(pulse)
	consents := deliverycounters.NewConsent(pulse)
	commandTally := deliverycounters.NewCommand(pulse)

	sessions := stores.NewSessions()
	subscribers := registries.NewSubscribers()
	revocations := identitystores.NewRevocations()
	notary := coordinators.NewNotary(authority, grantLifetime)
	verifier := coordinators.NewVerifier()
	dataRequests := registries.NewDataRequests(constants.DataRequestBytesMax)

	ingest := listeners.New(ingestConfig, sessions, subscribers, batches, sockets, listeners.Consents{Claims: notary, Verifies: verifier, Data: dataRequests})
	subscribe := deliverylisteners.New(streamConfig, authority, revocations, subscribers, streams)

	consentLimiter := throttling.NewKeyedLimiter(consentBurst, consentRefill, limiterIdle)
	verifyConfig := deliverylisteners.VerifyConfig{Wait: consentWait}

	commands := deliverylisteners.NewCommands(authority, revocations, sessions, commandTally)
	revoke := deliverylisteners.NewRevokes(authority, revocations, subscribers, commandTally)
	claim := deliverylisteners.NewClaimRequests(deliverylisteners.ClaimConfig{Wait: consentWait}, notary, sessions, consentLimiter)
	verify := deliverylisteners.NewVerifyRequests(verifyConfig, verifier, sessions, consentLimiter)
	verifyClanless := deliverylisteners.NewClanlessVerifyRequests(verifyConfig, verifier, sessions, consentLimiter)
	data := deliverylisteners.NewDataRequests(deliverylisteners.DataRequestConfig{Wait: consentWait}, authority, revocations, sessions, dataRequests, consentLimiter)

	facts := relayFacts(started, authority, ingestConfig, streamConfig)
	facts.Version, facts.Commit, facts.BuiltAt = buildFacts(version)
	reporter := reporters.New(reporters.Sources{
		Facts:       facts,
		Batches:     batches,
		Sockets:     sockets,
		Streams:     streams,
		Consents:    consents,
		Commands:    commandTally,
		Sessions:    sessions,
		Subscribers: subscribers,
		Revocations: revocations,
	})
	emitter := emitters.New(reporter, pulse, statsInterval, statsReaders)
	stats := deliverylisteners.NewStats(deliverylisteners.StatsConfig{
		Limiter:        throttling.NewKeyedLimiter(statsBurst, statsRefill, limiterIdle),
		TrustForwarded: trustForwarded,
		Keepalive:      statsKeepalive,
	}, emitter)
	go emitter.Run(context.Background())

	mux := http.NewServeMux()
	mux.Handle("/data", ingest)
	mux.Handle("GET /v1/clans/{clanId}/stream", subscribe)
	mux.Handle("POST /v1/clans/{clanId}/commands", deliverycounters.Counted(commands, commandTally.Request))
	mux.Handle("POST /v1/clans/{clanId}/revoke", deliverycounters.Counted(revoke, commandTally.Revoke))
	mux.Handle("POST /v1/clans/{clanId}/claim", deliverycounters.Counted(claim, consents.Claim))
	mux.Handle("POST /v1/clans/{clanId}/verify", deliverycounters.Counted(verify, consents.Verify))
	mux.Handle("POST /v1/verify", deliverycounters.Counted(verifyClanless, consents.Verify))
	mux.Handle("POST /v1/clans/{clanId}/data-requests", deliverycounters.Counted(data, consents.DataRequest))
	mux.Handle("GET /v1/stats", stats.Snapshot())
	mux.Handle("GET /v1/stats/stream", stats.Stream())
	var uptime deliverylisteners.UptimeSource
	if raw := os.Getenv("CLANSOCKET_WATCHDOG_URL"); raw != "" {
		watchdog, err := url.Parse(raw)
		if err != nil || watchdog.Scheme == "" || watchdog.Host == "" {
			log.Error("boot failed", "err", "CLANSOCKET_WATCHDOG_URL must be an absolute URL")
			os.Exit(1)
		}
		history := stats.History(watchdog)
		mux.Handle("GET /v1/history", history)
		mux.Handle("GET /v1/incidents", history)
		uptime = deliverylisteners.WatchdogUptime(watchdog)
	}
	mux.Handle("GET /v1/status.svg", stats.Badge(uptime))
	mux.Handle("GET /{$}", web.Page())
	mux.Handle("GET /assets/", web.Assets())
	mux.Handle("GET /.well-known/security.txt", web.SecurityTxt())

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Info("listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func requireEnv(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", errors.New(name + " is required")
	}
	return v, nil
}

func relayFacts(started time.Time, authority *policies.GrantAuthority, ingest listeners.Config, stream deliverylisteners.Config) deliverytypes.RelayFacts {
	key := authority.PublicKey()
	sum := sha256.Sum256(key)
	return deliverytypes.RelayFacts{
		GoVersion:             runtime.Version(),
		ProtocolVersion:       constants.ProtocolVersion,
		ContractSha256:        contract.Hash(),
		StartedAtMs:           started.UnixMilli(),
		SigningKey:            base64.RawURLEncoding.EncodeToString(key),
		SigningKeyFingerprint: hex.EncodeToString(sum[:fingerprintSize]),
		GrantLifetimeSeconds:  int64(grantLifetime.Seconds()),
		Limits: deliverytypes.Limits{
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
			ConsentWaitSeconds:        int64(consentWait.Seconds()),
			UpgradeBurst:              upgradeBurst,
			UpgradeRefillPerSecond:    upgradeRefill,
			ConsentBurst:              consentBurst,
			ConsentRefillPerSecond:    consentRefill,
			DataRequestSecondsMax:     constants.DataRequestSecondsMax,
			DataRequestBytesMax:       constants.DataRequestBytesMax,
		},
	}
}

func buildFacts(release string) (string, string, string) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return release, "", ""
	}
	return vcsFacts(release, info.Settings)
}

func vcsFacts(release string, settings []debug.BuildSetting) (string, string, string) {
	var commit, builtAt string
	modified := false
	for _, s := range settings {
		switch s.Key {
		case vcsRevision:
			commit = s.Value
		case vcsTime:
			builtAt = s.Value
		case vcsModified:
			modified = s.Value == "true"
		}
	}
	if modified && commit != "" {
		commit += modifiedSuffix
	}
	return release, commit, builtAt
}
