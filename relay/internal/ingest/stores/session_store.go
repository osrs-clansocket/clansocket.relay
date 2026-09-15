// Package stores holds process-local ingest state.
//
// Everything here is lost on restart and rebuilt by reconnection. That is the
// design rather than a gap: a session describes a live socket, and a socket
// does not survive the process either.
package stores

import (
	"sync"
	"time"

	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/caches"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/throttling"
	"github.com/osrs-clansocket/clansocket-go-app/internal/ingest/types"
)

// Session is one connected plugin socket and everything scoped to it.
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

// Sessions is the live socket table.
type Sessions struct {
	mu   sync.RWMutex
	byID map[string]*Session
}

// NewSessions builds an empty table.
func NewSessions() *Sessions {
	return &Sessions{byID: make(map[string]*Session)}
}

// Open registers a session.
func (s *Sessions) Open(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[sess.ID] = sess
}

// Close deregisters a session by id.
func (s *Sessions) Close(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

// Get returns a session by id.
func (s *Sessions) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.byID[id]
	return sess, ok
}

// Count reports how many sockets are open.
func (s *Sessions) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.byID)
}

// ForClan returns the sessions attributed to a clan.
//
// This is what makes the consumer-to-plugin direction addressable: a command
// names a clan and optionally an account, and this resolves it to live sockets.
// A command for a clan with nobody online resolves to nothing and is dropped,
// which is the same best-effort property the other direction has.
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
