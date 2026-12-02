package reporters

import (
	"os"
	"runtime"
	"time"

	"clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/delivery/types"
	identitystores "clansocket-go-app/internal/identity/stores"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
	ingeststores "clansocket-go-app/internal/ingest/stores"
)

const procFDs = "/proc/self/fd"

type Sources struct {
	Facts       types.RelayFacts
	Batches     *ingestcounters.Batch
	Sockets     *ingestcounters.Socket
	Streams     *counters.Subscriber
	Consents    *counters.Consent
	Commands    *counters.Command
	Sessions    *ingeststores.Sessions
	Subscribers *registries.Subscribers
	Revocations *identitystores.Revocations
}

type Reporter struct {
	src Sources
}

func New(src Sources) *Reporter {
	return &Reporter{src: src}
}

func (r *Reporter) Snapshot(now time.Time) types.Stats {
	second := now.Unix()
	batch := r.src.Batches.Read(second)
	socket := r.src.Sockets.Read(second)
	stream := r.src.Streams.Read(second)
	consent := r.src.Consents.Read()
	command := r.src.Commands.Read()
	sessions := r.src.Sessions.Census()
	subs := r.src.Subscribers.Census()
	dropped := r.src.Subscribers.Dropped()

	facts := r.src.Facts
	facts.ServerTimeMs = now.UnixMilli()

	return types.Stats{
		Schema: types.StatsSchema,
		Relay:  facts,
		Live: types.LiveFigures{
			PluginsOnline:        sessions.Open,
			PluginsAuthenticated: sessions.Authenticated,
			StreamsOpen:          subs.Streams,
			ConsumersOnline:      subs.Consumers,
			ClansLive:            sessions.Clans,
			ClansStreamed:        subs.Clans,
			RevocationsHeld:      r.src.Revocations.Count(),
			EventsInPerSecond:    batch.EventsPerSecond,
			EventsOutPerSecond:   stream.EventsPerSecond,
			BytesInPerSecond:     socket.BytesInPerSecond + stream.BytesInPerSecond,
			BytesOutPerSecond:    socket.BytesOutPerSecond + stream.BytesOutPerSecond,
		},
		Totals: types.Totals{
			PluginConnections:     socket.Connections,
			PluginAuthentications: socket.Authenticated,
			StreamConnections:     stream.Connections,
			StreamAuthentications: stream.Authenticated,
			EventsAccepted:        batch.EventsAccepted,
			EventsDelivered:       stream.EventsDelivered,
			BytesIn:               socket.BytesIn + stream.BytesIn,
			BytesOut:              socket.BytesOut + stream.BytesOut,
			Claims:                consent.Claims,
			Verifies:              consent.Verifies,
			DataRequests:          consent.DataRequests,
			CommandRequests:       command.Requests,
			Commands:              command.ByType,
			CommandFramesSent:     command.FramesSent,
			Revokes:               command.Revokes,
			StreamsRevoked:        command.StreamsRevoked,
		},
		Latency: types.Latency{
			PluginPingP50Ms:        socket.PingP50Ms,
			PluginPingP95Ms:        socket.PingP95Ms,
			PluginPingP99Ms:        socket.PingP99Ms,
			StreamPingP50Ms:        stream.PingP50Ms,
			StreamPingP95Ms:        stream.PingP95Ms,
			StreamPingP99Ms:        stream.PingP99Ms,
			PluginSessionP50Second: socket.SessionP50Second,
			StreamSessionP50Second: stream.SessionP50Second,
		},
		Health: types.Health{
			Refusals:           batch.Refused,
			PluginDisconnects:  socket.Disconnects,
			StreamDisconnects:  stream.Disconnects,
			StreamAuthFailures: stream.AuthFailures,
			Duplicates:         batch.Duplicates,
			Throttled:          batch.Throttled,
			SlowConsumerDrops:  dropped,
			ProtocolRefusals:   socket.Disconnects[string(ingestcounters.CauseProtocolMismatch)],
			IdentityTimeouts:   socket.Disconnects[string(ingestcounters.CauseIdentityTimeout)],
			DedupRatio:         ratio(batch.Duplicates, batch.EventsAccepted+batch.Duplicates),
			DeliveryRatio:      ratio(stream.EventsDelivered, stream.EventsDelivered+dropped),
			FanOutRatio:        ratio(stream.EventsDelivered, batch.EventsAccepted),
		},
		Mix:     batch.Accepted,
		Process: process(),
	}
}

func (r *Reporter) Moving(s types.Stats) bool {
	l := s.Live
	return l.EventsInPerSecond > 0 || l.EventsOutPerSecond > 0 || l.BytesInPerSecond > 0 || l.BytesOutPerSecond > 0
}

func ratio(part, whole uint64) *float64 {
	if whole == 0 {
		return nil
	}
	r := float64(part) / float64(whole)
	return &r
}

func process() types.Process {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	p := types.Process{
		MemoryBytes: mem.Sys,
		HeapBytes:   mem.HeapAlloc,
		Goroutines:  runtime.NumGoroutine(),
		GCCycles:    mem.NumGC,
	}
	if mem.NumGC > 0 {
		p.GCPauseMs = float64(mem.PauseNs[(mem.NumGC+255)%256]) / float64(time.Millisecond)
	}
	if fds, err := os.ReadDir(procFDs); err == nil {
		p.OpenFiles = len(fds)
	}
	return p
}
