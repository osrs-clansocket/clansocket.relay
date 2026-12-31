package reporters

import "relay/core/types"

func (r *Reporter) Figures() types.RelayFigures {
	return types.RelayFigures{
		StartedAtMs: r.started.Load(),
		Dropped:     r.src.Subscribers.Dropped(),
		Batches:     r.src.Batches.Totals(),
		Sockets:     r.src.Sockets.Totals(),
		Streams:     r.src.Streams.Totals(),
		Consents:    r.src.Consents.Read(),
		Commands:    r.src.Commands.Read(),
	}
}

func (r *Reporter) Take(held types.RelayFigures) {
	r.started.Store(held.StartedAtMs)
	r.src.Subscribers.TakeDropped(held.Dropped)
	r.src.Batches.Take(held.Batches)
	r.src.Sockets.Take(held.Sockets)
	r.src.Streams.Take(held.Streams)
	r.src.Consents.Take(held.Consents)
	r.src.Commands.Take(held.Commands)
}
