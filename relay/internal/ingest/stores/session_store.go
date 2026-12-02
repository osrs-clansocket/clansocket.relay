package stores

import (
	"sync"
	"sync/atomic"
	"time"

	"clansocket-go-app/internal/ingest/caches"
	"clansocket-go-app/internal/ingest/counters"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

type RejectCounts struct {
	Unauthed  int
	Stale     int
	LoggedOut int
}

type Session struct {
	ID        string
	Identity  types.Identity
	Bucket    *throttling.Bucket
	Snapshots *caches.Snapshots
	Out       chan types.Frame
	OpenedAt  time.Time
	LastSeq   int64
	Rejects   RejectCounts
	Closing   counters.Closing

	authenticated atomic.Bool
	mu            sync.RWMutex
	clanID        string
	clanVerified  bool
	accountHash   string
	foldedRSN     string
	pluginVersion string
}

func (s *Session) MarkAuthenticated() bool {
	return !s.authenticated.Swap(true)
}

func (s *Session) Authenticated() bool {
	return s.authenticated.Load()
}

func (s *Session) SetClan(id string, verified bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clanID = id
	s.clanVerified = verified
}

func (s *Session) Clan() (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clanID, s.clanVerified
}

func (s *Session) SetAccount(accountHash, rsn string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accountHash = accountHash
	s.foldedRSN = types.FoldRSN(rsn)
}

func (s *Session) Account() (string, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accountHash, s.foldedRSN
}

func (s *Session) SetPluginVersion(version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pluginVersion = version
}

func (s *Session) PluginVersion() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pluginVersion
}

type Sessions struct {
	mu   sync.RWMutex
	byID map[string]*Session
}

func NewSessions() *Sessions {
	return &Sessions{byID: make(map[string]*Session)}
}

func (s *Sessions) Open(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[sess.ID] = sess
}

func (s *Sessions) Close(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

func (s *Sessions) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.byID[id]
	return sess, ok
}

func (s *Sessions) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.byID)
}

type SessionCensus struct {
	Open          int
	Authenticated int
	Clans         int
}

func (s *Sessions) Census() SessionCensus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	census := SessionCensus{Open: len(s.byID)}
	clans := make(map[string]struct{})
	for _, sess := range s.byID {
		if !sess.Authenticated() {
			continue
		}
		census.Authenticated++
		if id, verified := sess.Clan(); verified && id != "" {
			clans[id] = struct{}{}
		}
	}
	census.Clans = len(clans)
	return census
}

func (s *Sessions) ForClan(clanID string) []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []*Session
	for _, sess := range s.byID {
		if id, _ := sess.Clan(); id == clanID {
			out = append(out, sess)
		}
	}
	return out
}

func (s *Sessions) Deliver(clanID string, f types.Frame) int {
	return s.deliverWhere(f, func(sess *Session) bool {
		id, _ := sess.Clan()
		return id == clanID
	})
}

func (s *Sessions) DeliverToAccount(clanID, accountHash string, f types.Frame) int {
	return s.deliverWhere(f, func(sess *Session) bool {
		id, _ := sess.Clan()
		hash, _ := sess.Account()
		return id == clanID && hash == accountHash
	})
}

func (s *Sessions) AccountVersions(clanID, accountHash string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []string
	for _, sess := range s.byID {
		id, _ := sess.Clan()
		hash, _ := sess.Account()
		if sess.Out != nil && id == clanID && hash == accountHash {
			out = append(out, sess.PluginVersion())
		}
	}
	return out
}

func (s *Sessions) HoldsAccount(accountHash string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, sess := range s.byID {
		if hash, _ := sess.Account(); hash == accountHash {
			return true
		}
	}
	return false
}

func (s *Sessions) DeliverToRSN(rsn string, f types.Frame) int {
	folded := types.FoldRSN(rsn)
	return s.deliverWhere(f, func(sess *Session) bool {
		_, sessionRSN := sess.Account()
		return folded != "" && sessionRSN == folded
	})
}

func (s *Sessions) deliverWhere(f types.Frame, matches func(*Session) bool) int {
	s.mu.RLock()
	targets := make([]*Session, 0)
	for _, sess := range s.byID {
		if sess.Out != nil && matches(sess) {
			targets = append(targets, sess)
		}
	}
	s.mu.RUnlock()

	sent := 0
	for _, sess := range targets {
		select {
		case sess.Out <- f:
			sent++
		default:
		}
	}
	return sent
}
