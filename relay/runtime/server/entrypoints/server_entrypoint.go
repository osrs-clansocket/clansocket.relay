package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"relay/core/constants"
	"relay/core/declarations"
	"relay/core/policies"
	"relay/runtime/coordinators"
	"relay/runtime/counters"
	"relay/runtime/decorators"
	"relay/runtime/emitters"
	"relay/runtime/endpoints"
	"relay/runtime/factories"
	"relay/runtime/listeners"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/reporters"
	"relay/runtime/schedulers"
	"relay/runtime/signals"
	"relay/runtime/state"
	"relay/runtime/throttling"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	started := time.Now()

	dev := len(os.Args) > 1 && os.Args[1] == constants.DevFlag
	addr, seed, err := bootValues(dev, os.Args[1:])
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}
	if dev {
		log.Info("development start: loopback address and a seed held in memory alone", "addr", addr)
	}
	authority, err := policies.GrantAuthorityFromSeed(seed)
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	eventTypes, err := declarations.EventTypes()
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	trustForwarded := os.Getenv("CLANSOCKET_BEHIND_PROXY") == "1"
	ingestConfig := listeners.SocketConfig{
		Freshness:       constants.IdentityFreshness,
		UnauthedBurst:   constants.UnauthedBurst,
		UnauthedRefill:  constants.UnauthedRefill,
		AuthedBurst:     constants.AuthedBurst,
		AuthedRefill:    constants.AuthedRefill,
		SocketsPerHash:  constants.SocketsPerHash,
		ReadLimit:       constants.SocketReadLimit,
		IdentityTimeout: constants.IdentityTimeout,
		PingInterval:    constants.SocketPing,
		PongTimeout:     constants.SocketPongWait,
		UpgradeLimiter:  throttling.NewAddressLimiter(constants.UpgradeBurst, constants.UpgradeRefill, constants.LimiterIdle),
		TrustForwarded:  trustForwarded,
	}
	streamConfig := listeners.ConsumerConfig{
		Buffer:         constants.ConsumerBuffer,
		ReadLimit:      constants.ConsumerReadLimit,
		AuthTimeout:    constants.ConsumerAuthWait,
		PingInterval:   constants.ConsumerPing,
		PongTimeout:    constants.ConsumerPongWait,
		Unproven:       throttling.NewAccountCap(constants.ConsumerUnproven),
		Failures:       throttling.NewKeyedLimiter(constants.ConsumerFailBurst, constants.ConsumerFailRefill, constants.LimiterIdle),
		TrustForwarded: trustForwarded,
	}

	pulse := signals.NewPulse()
	batches := counters.NewBatch(pulse, append(eventTypes, constants.TypeClanConfigReq))
	sockets := counters.NewSocket(pulse)
	streams := counters.NewSubscriber(pulse)
	consents := counters.NewConsent(pulse)
	commandTally := counters.NewCommand(pulse)

	sessions := registries.NewSessions()
	subscribers := registries.NewSubscribers()
	revocations := state.NewRevocations()
	notary := coordinators.NewNotary(authority, constants.GrantLifetime)
	verifier := coordinators.NewVerifier()
	dataRequests := registries.NewDataRequests(constants.DataRequestBytesMax)

	ingest := listeners.NewSocketListener(ingestConfig, sessions, subscribers, batches, sockets, listeners.Consents{Claims: notary, Verifies: verifier, Data: dataRequests})
	subscribe := listeners.NewConsumerListener(streamConfig, authority, revocations, subscribers, streams)

	promptLimiter := throttling.NewPromptLimiter(
		throttling.NewKeyedLimiter(constants.PromptBurst, constants.PromptRefill, constants.LimiterIdle),
		throttling.NewKeyedLimiter(constants.ConsentBurst, constants.ConsentRefill, constants.LimiterIdle),
	)
	dataLimiter := throttling.NewKeyedLimiter(constants.ConsentBurst, constants.ConsentRefill, constants.LimiterIdle)
	claimConfig := endpoints.ClaimConfig{Wait: constants.ConsentWait, TrustForwarded: trustForwarded}
	verifyConfig := endpoints.VerifyConfig{Wait: constants.ConsentWait, TrustForwarded: trustForwarded}

	commands := endpoints.NewCommands(authority, revocations, sessions, commandTally)
	revoke := endpoints.NewRevokes(authority, revocations, subscribers, commandTally)
	claim := endpoints.NewClaimRequests(claimConfig, notary, sessions, promptLimiter)
	verify := endpoints.NewVerifyRequests(verifyConfig, verifier, sessions, promptLimiter)
	verifyClanless := endpoints.NewClanlessVerifyRequests(verifyConfig, verifier, sessions, promptLimiter)
	data := endpoints.NewDataRequests(endpoints.DataRequestConfig{Wait: constants.ConsentWait}, authority, revocations, sessions, dataRequests, dataLimiter)

	facts := factories.RelayFacts(started, authority, ingestConfig, streamConfig)
	facts.Version, facts.Commit, facts.BuiltAt = readers.BuildFacts(version)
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
	emitter := emitters.New(reporter, pulse, constants.StatsInterval, constants.StatsReaders)
	statsLimiter := throttling.NewAddressLimiter(constants.StatsBurst, constants.StatsRefill, constants.LimiterIdle)
	stats := endpoints.NewStats(endpoints.StatsConfig{
		Limiter:        statsLimiter,
		TrustForwarded: trustForwarded,
		Keepalive:      constants.StatsKeepalive,
		PerAddress:     constants.StatsPerAddress,
	}, emitter)
	go emitter.Run(context.Background())
	go schedulers.Pruning{
		Interval: constants.PruneInterval,
		Held:     []schedulers.Pruned{ingest, subscribe, promptLimiter, dataLimiter, statsLimiter},
	}.Run(context.Background())

	mux := http.NewServeMux()
	mux.Handle("/data", ingest)
	mux.Handle("GET /v1/clans/{clanId}/stream", subscribe)
	mux.Handle("POST /v1/clans/{clanId}/commands", decorators.Counted(commands, commandTally.Request))
	mux.Handle("POST /v1/clans/{clanId}/revoke", decorators.Counted(revoke, commandTally.Revoke))
	mux.Handle("POST /v1/clans/{clanId}/claim", decorators.Counted(claim, consents.Claim))
	mux.Handle("POST /v1/clans/{clanId}/verify", decorators.Counted(verify, consents.Verify))
	mux.Handle("POST /v1/verify", decorators.Counted(verifyClanless, consents.Verify))
	mux.Handle("POST /v1/clans/{clanId}/data-requests", decorators.Counted(data, consents.DataRequest))
	mux.Handle("GET /v1/stats", stats.Snapshot())
	mux.Handle("GET /v1/stats/stream", stats.Stream())
	var uptime readers.UptimeSource
	if raw := os.Getenv("CLANSOCKET_WATCHDOG_URL"); raw != "" {
		watchdog, err := url.Parse(raw)
		if err != nil || watchdog.Scheme == "" || watchdog.Host == "" {
			log.Error("boot failed", "err", "CLANSOCKET_WATCHDOG_URL must be an absolute URL")
			os.Exit(1)
		}
		history := stats.History(watchdog)
		mux.Handle("GET /v1/history", history)
		mux.Handle("GET /v1/incidents", history)
		uptime = readers.WatchdogUptime(watchdog)
	}
	mux.Handle("GET /v1/status.svg", stats.Badge(uptime))
	page, err := endpoints.Page()
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}
	assets, err := endpoints.Assets()
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}
	mux.Handle("GET /{$}", page)
	mux.Handle("GET /assets/", assets)
	mux.Handle("GET /.well-known/security.txt", endpoints.SecurityTxt())

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: constants.HeaderReadWait,
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
	log.Info("listening", "addr", addr)
	if err := signals.Notify(os.Getenv(signals.NoticeSocketVar), signals.Ready); err != nil {
		log.Error("systemd notice failed", "err", err)
	}
	if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func devAddress(words []string) (string, error) {
	if len(words) == 0 {
		return net.JoinHostPort(constants.DevHost, constants.DevPort), nil
	}
	port, err := strconv.ParseUint(words[0], 10, 16)
	if err != nil || port < constants.DevPortLeast || len(words) > 1 {
		return "", errors.New("a development start takes one port from 1024 to 65535, or none")
	}
	return net.JoinHostPort(constants.DevHost, strconv.FormatUint(port, 10)), nil
}

func bootValues(dev bool, words []string) (string, string, error) {
	if dev {
		if os.Getenv("CLANSOCKET_ADDR") != "" || os.Getenv("CLANSOCKET_SIGNING_SEED") != "" {
			return "", "", errors.New("a development start takes no CLANSOCKET_ADDR or CLANSOCKET_SIGNING_SEED")
		}
		addr, err := devAddress(words[1:])
		if err != nil {
			return "", "", err
		}
		raw := make([]byte, constants.DevSeedBytes)
		if _, err := rand.Read(raw); err != nil {
			return "", "", err
		}
		return addr, base64.RawURLEncoding.EncodeToString(raw), nil
	}
	addr, err := requireEnv("CLANSOCKET_ADDR")
	if err != nil {
		return "", "", err
	}
	seed, err := requireEnv("CLANSOCKET_SIGNING_SEED")
	if err != nil {
		return "", "", err
	}
	return addr, seed, nil
}

func requireEnv(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", errors.New(name + " is required")
	}
	return v, nil
}
