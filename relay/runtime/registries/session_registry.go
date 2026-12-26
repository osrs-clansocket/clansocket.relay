package registries

import (
	"sync"

	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

type Sessions struct {
	mu   sync.RWMutex
	byID map[string]*state.Session
}

func NewSessions() *Sessions {
	return &Sessions{byID: make(map[string]*state.Session)}
}

func (s *Sessions) Open(sess *state.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[sess.ID] = sess
}

func (s *Sessions) Close(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

func (s *Sessions) Get(id string) (*state.Session, bool) {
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

func (s *Sessions) ForClan(clanID string) []*state.Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []*state.Session
	for _, sess := range s.byID {
		if id, _ := sess.Clan(); id == clanID {
			out = append(out, sess)
		}
	}
	return out
}

func (s *Sessions) Deliver(clanID string, f types.Frame) int {
	return s.deliverWhere(f, func(sess *state.Session) bool {
		id, _ := sess.Clan()
		return id == clanID
	})
}

func (s *Sessions) DeliverToAccount(clanID, accountHash string, f types.Frame) int {
	return s.deliverWhere(f, func(sess *state.Session) bool {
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
	return s.holds(func(sess *state.Session) bool {
		hash, _ := sess.Account()
		return hash == accountHash
	})
}

func (s *Sessions) HoldsClan(clanID string) bool {
	return s.holds(func(sess *state.Session) bool {
		id, _ := sess.Clan()
		return sess.Out != nil && id == clanID
	})
}

func (s *Sessions) HoldsRSN(rsn string) bool {
	folded := rules.FoldRSN(rsn)
	return s.holds(func(sess *state.Session) bool {
		_, sessionRSN := sess.Account()
		return sess.Out != nil && folded != "" && sessionRSN == folded
	})
}

func (s *Sessions) holds(matches func(*state.Session) bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, sess := range s.byID {
		if matches(sess) {
			return true
		}
	}
	return false
}

func (s *Sessions) Yielded(accountHash, run string) (*state.Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, sess := range s.byID {
		if sess.Yield(accountHash, run) {
			return sess, true
		}
	}
	return nil, false
}

func (s *Sessions) DeliverToRSN(rsn string, f types.Frame) int {
	folded := rules.FoldRSN(rsn)
	return s.deliverWhere(f, func(sess *state.Session) bool {
		_, sessionRSN := sess.Account()
		return folded != "" && sessionRSN == folded
	})
}

func (s *Sessions) deliverWhere(f types.Frame, matches func(*state.Session) bool) int {
	s.mu.RLock()
	targets := make([]*state.Session, 0)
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
