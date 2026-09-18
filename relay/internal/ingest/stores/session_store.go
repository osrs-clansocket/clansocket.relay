package stores

import (
	"sync"
	"time"

	"clansocket-go-app/internal/ingest/caches"
	"clansocket-go-app/internal/ingest/throttling"
	"clansocket-go-app/internal/ingest/types"
)

type Session struct {
	ID            string
	Authenticated bool
	Welcomed      bool
	Identity      types.Identity
	Bucket        *throttling.Bucket
	Dedup         *caches.Dedup
	Out           chan types.Frame
	OpenedAt      time.Time

	mu           sync.RWMutex
	clanID       string
	clanVerified bool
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
	s.mu.RLock()
	targets := make([]*Session, 0)
	for _, sess := range s.byID {
		if id, _ := sess.Clan(); id == clanID && sess.Out != nil {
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
