package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	deliverylisteners "clansocket-go-app/internal/delivery/listeners"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/identity/coordinators"
	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/listeners"
	"clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/throttling"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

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

	tally := counters.NewBatch()
	sessions := stores.NewSessions()
	subscribers := registries.NewSubscribers()
	revocations := identitystores.NewRevocations()
	notary := coordinators.NewNotary(authority, 180*24*time.Hour)
	verifier := coordinators.NewVerifier()

	ingest := listeners.New(listeners.Config{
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
		UpgradeLimiter:  throttling.NewKeyedLimiter(20, 20.0/60.0, 10*time.Minute),
		TrustForwarded:  os.Getenv("CLANSOCKET_BEHIND_PROXY") == "1",
	}, sessions, subscribers, tally, notary, verifier)

	subscribe := deliverylisteners.New(deliverylisteners.Config{
		Buffer:       256,
		ReadLimit:    1 << 16,
		AuthTimeout:  5 * time.Second,
		PingInterval: 30 * time.Second,
		PongTimeout:  90 * time.Second,
	}, authority, revocations, subscribers)

	consentLimiter := throttling.NewKeyedLimiter(5, 0.1, 10*time.Minute)
	verifyConfig := deliverylisteners.VerifyConfig{Wait: 60 * time.Second}

	commands := deliverylisteners.NewCommands(authority, revocations, sessions)
	revoke := deliverylisteners.NewRevokes(authority, revocations, subscribers)
	claim := deliverylisteners.NewClaimRequests(deliverylisteners.ClaimConfig{Wait: 60 * time.Second}, notary, sessions, consentLimiter)
	verify := deliverylisteners.NewVerifyRequests(verifyConfig, verifier, sessions, consentLimiter)
	verifyClanless := deliverylisteners.NewClanlessVerifyRequests(verifyConfig, verifier, sessions, consentLimiter)

	mux := http.NewServeMux()
	mux.Handle("/data", ingest)
	mux.Handle("GET /v1/clans/{clanId}/stream", subscribe)
	mux.Handle("POST /v1/clans/{clanId}/commands", commands)
	mux.Handle("POST /v1/clans/{clanId}/revoke", revoke)
	mux.Handle("POST /v1/clans/{clanId}/claim", claim)
	mux.Handle("POST /v1/clans/{clanId}/verify", verify)
	mux.Handle("POST /v1/verify", verifyClanless)
	mux.HandleFunc("/metrics", metricsHandler(tally, sessions, subscribers, revocations))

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

func metricsHandler(tally *counters.Batch, sessions *stores.Sessions, subscribers *registries.Subscribers, revocations *identitystores.Revocations) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		snap := tally.Read()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sockets":     sessions.Count(),
			"subscribers": subscribers.Count(),
			"accepted":    snap.Accepted,
			"refused":     snap.Refused,
			"duplicates":  snap.Duplicates,
			"throttled":   snap.Throttled,
			"dropped":     subscribers.Dropped(),
			"revoked":     revocations.Count(),
		})
	}
}
