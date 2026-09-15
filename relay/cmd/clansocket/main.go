// Command clansocket runs the conduit.
package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/counters"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/listeners"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/stores"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	addr, err := requireEnv("CLANSOCKET_ADDR")
	if err != nil {
		log.Error("boot failed", "err", err)
		os.Exit(1)
	}

	tally := counters.NewBatch()
	sessions := stores.NewSessions()

	listener := listeners.New(listeners.Config{
		Freshness:      10 * time.Minute,
		DedupWindow:    2 * time.Minute,
		BucketSize:     120,
		BucketRefill:   20,
		SocketsPerHash: 2,
		ReadLimit:      1 << 20,
	}, sessions, discardSink{}, tally)

	mux := http.NewServeMux()
	mux.Handle("/data", listener)
	mux.HandleFunc("/metrics", metricsHandler(tally, sessions))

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

// requireEnv reads a variable that has no sensible default.
//
// A missing variable errors at boot rather than falling back. A silent default
// is how a port ends up as 3000 in production because nobody set it, and how a
// token ends up empty for the same reason.
func requireEnv(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", errors.New(name + " is required")
	}
	return v, nil
}

// discardSink is the Phase 1 terminator: ingest is proven by the counters
// before fan-out exists to receive anything.
type discardSink struct{}

func (discardSink) Forward(types.Tagged) {}

// metricsHandler exposes counts and shapes. It exposes no payload content, and
// there is none held to expose.
func metricsHandler(tally *counters.Batch, sessions *stores.Sessions) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		snap := tally.Read()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sockets":    sessions.Count(),
			"accepted":   snap.Accepted,
			"refused":    snap.Refused,
			"duplicates": snap.Duplicates,
			"throttled":  snap.Throttled,
		})
	}
}
