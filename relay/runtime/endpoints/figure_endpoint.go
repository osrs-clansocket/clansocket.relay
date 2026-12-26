package endpoints

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"relay/presentation/writers"
	"relay/runtime/emitters"
	"relay/runtime/readers"
	"relay/runtime/throttling"
)

const (
	sseEvent     = "event: stats\ndata: "
	sseEnd       = "\n\n"
	sseKeepalive = "event: alive\ndata: {}\n\n"
)

type StatsConfig struct {
	Limiter        *throttling.AddressLimiter
	TrustForwarded bool
	Keepalive      time.Duration
	PerAddress     int
}

type Stats struct {
	cfg     StatsConfig
	emitter *emitters.Emitter
	mu      sync.Mutex
	open    map[string]int
}

func NewStats(cfg StatsConfig, emitter *emitters.Emitter) *Stats {
	return &Stats{cfg: cfg, emitter: emitter, open: make(map[string]int)}
}

func (s *Stats) hold(client string) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.PerAddress > 0 && s.open[client] >= s.cfg.PerAddress {
		return nil, false
	}
	s.open[client]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.open[client]--
		if s.open[client] <= 0 {
			delete(s.open, client)
		}
	}, true
}

func (s *Stats) client(r *http.Request) string {
	return readers.ClientIP(r, s.cfg.TrustForwarded)
}

func (s *Stats) allowed(r *http.Request) bool {
	return s.cfg.Limiter.Allow(s.client(r), time.Now())
}

func (s *Stats) admit(w http.ResponseWriter, r *http.Request) bool {
	readOnlyHeaders(w)
	if !s.allowed(r) {
		w.WriteHeader(http.StatusTooManyRequests)
		return false
	}
	return true
}

func (s *Stats) Snapshot() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.admit(w, r) {
			return
		}
		data := s.emitter.Frame(time.Now())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
}

func (s *Stats) Stream() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.admit(w, r) {
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		release, held := s.hold(s.client(r))
		if !held {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		defer release()
		frames, leave, ok := s.emitter.Join()
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer leave()

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Accel-Buffering", "no")
		if !writeEvent(w, flusher, s.emitter.Frame(time.Now())) {
			return
		}

		var keepalive <-chan time.Time
		if s.cfg.Keepalive > 0 {
			ticker := time.NewTicker(s.cfg.Keepalive)
			defer ticker.Stop()
			keepalive = ticker.C
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case data := <-frames:
				if !writeEvent(w, flusher, data) {
					return
				}
			case <-keepalive:
				if _, err := w.Write([]byte(sseKeepalive)); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	})
}

const (
	badgeLabel   = "ClanSocket"
	badgeHealthy = 0.99
)

func (s *Stats) Badge(uptime readers.UptimeSource) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.admit(w, r) {
			return
		}
		snap := s.emitter.Snapshot(time.Now())
		value := fmt.Sprintf("online · %d plugins", snap.Live.PluginsOnline)
		fill := writers.BadgeGood
		if uptime != nil {
			if share, ok := uptime(s.client(r)); ok {
				value += fmt.Sprintf(" · %.2f%% 24h", share*100)
				if share < badgeHealthy {
					fill = writers.BadgeWarn
				}
			}
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		_, _ = w.Write(writers.Badge(badgeLabel, value, fill))
	})
}

func writeEvent(w http.ResponseWriter, flusher http.Flusher, data []byte) bool {
	frame := make([]byte, 0, len(sseEvent)+len(data)+len(sseEnd))
	frame = append(frame, sseEvent...)
	frame = append(frame, data...)
	frame = append(frame, sseEnd...)
	if _, err := w.Write(frame); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

func readOnlyHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
}
