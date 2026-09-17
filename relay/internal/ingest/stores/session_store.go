package stores

import (
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/caches"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/throttling"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

type Session struct {
	ID            string
	Authenticated bool
	ClanID        string
	ClanVerified  bool
	Identity      types.Identity
	Bucket        *throttling.Bucket
	Dedup         *caches.Dedup
	OpenedAt      time.Time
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
		if sess.ClanID == clanID {
			out = append(out, sess)
		}
	}
	return out
}
