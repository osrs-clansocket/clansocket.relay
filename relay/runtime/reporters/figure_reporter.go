package reporters

import (
	"sync/atomic"
	"time"

	"relay/core/constants"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/readers"
	"relay/runtime/registries"
	"relay/runtime/state"
)

type Sources struct {
	Facts       types.RelayFacts
	Batches     *counters.Batch
	Sockets     *counters.Socket
	Streams     *counters.Subscriber
	Consents    *counters.Consent
	Commands    *counters.Command
	Sessions    *registries.Sessions
	Subscribers *registries.Subscribers
	Revocations *state.Revocations
}

type Reporter struct {
	src     Sources
	started atomic.Int64
}

func New(src Sources) *Reporter {
	r := &Reporter{src: src}
	r.started.Store(src.Facts.StartedAtMs)
	return r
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
	facts.StartedAtMs = r.started.Load()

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
			PlayersStreamed:      subs.Players,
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
			PlayerClaims:          consent.PlayerClaims,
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
			ProtocolRefusals:   socket.Disconnects[string(constants.CauseProtocolMismatch)],
			IdentityTimeouts:   socket.Disconnects[string(constants.CauseIdentityTimeout)],
			DedupRatio:         rules.Ratio(batch.Duplicates, batch.EventsAccepted+batch.Duplicates),
			DeliveryRatio:      rules.Ratio(stream.EventsDelivered, stream.EventsDelivered+dropped),
			FanOutRatio:        rules.Ratio(stream.EventsDelivered, batch.EventsAccepted),
		},
		Mix:     batch.Accepted,
		Process: readers.Process(),
	}
}

func (r *Reporter) Moving(s types.Stats) bool {
	l := s.Live
	return l.EventsInPerSecond > 0 || l.EventsOutPerSecond > 0 || l.BytesInPerSecond > 0 || l.BytesOutPerSecond > 0
}
