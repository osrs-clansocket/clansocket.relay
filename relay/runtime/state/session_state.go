package state

import (
	"sync"
	"sync/atomic"
	"time"

	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/caches"
	"relay/runtime/throttling"
)

type Session struct {
	ID        string
	Identity  types.Identity
	Bucket    *throttling.Bucket
	Snapshots *caches.Snapshots
	Out       chan types.Frame
	OpenedAt  time.Time
	LastSeq   int64
	Rejects   types.RejectCounts
	Closing   Closing
	End       func()

	authenticated atomic.Bool
	mu            sync.RWMutex
	clanID        string
	clanVerified  bool
	accountHash   string
	foldedRSN     string
	pluginVersion string
	run           string
}

func SessionOf(held types.SessionState, out chan types.Frame, end func()) (*Session, error) {
	snapshots, err := caches.SnapshotsOf(held.Snapshots)
	if err != nil {
		return nil, err
	}
	s := &Session{
		ID: held.ID, Identity: held.Identity, OpenedAt: held.OpenedAt, LastSeq: held.LastSeq, Rejects: held.Rejects,
		Bucket: throttling.BucketOf(held.Bucket), Snapshots: snapshots, Out: out, End: end,
		clanID: held.ClanID, clanVerified: held.IsClanVerified, accountHash: held.AccountHash,
		foldedRSN: held.FoldedRSN, pluginVersion: held.PluginVersion, run: held.Run,
	}
	s.authenticated.Store(held.IsAuthenticated)
	return s, nil
}

func (s *Session) State() types.SessionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return types.SessionState{
		ID: s.ID, Identity: s.Identity, OpenedAt: s.OpenedAt, LastSeq: s.LastSeq, Rejects: s.Rejects,
		IsAuthenticated: s.Authenticated(), ClanID: s.clanID, IsClanVerified: s.clanVerified,
		AccountHash: s.accountHash, FoldedRSN: s.foldedRSN, PluginVersion: s.pluginVersion, Run: s.run,
		Bucket: s.Bucket.State(), Snapshots: s.Snapshots.State(),
	}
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
	s.foldedRSN = rules.FoldRSN(rsn)
}

func (s *Session) Account() (string, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accountHash, s.foldedRSN
}

func (s *Session) SetRun(run string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.run = run
}

func (s *Session) Leave() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	left := s.accountHash
	s.accountHash, s.foldedRSN = "", ""
	return left
}

func (s *Session) Yield(accountHash, run string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run == "" || s.run != run || s.accountHash != accountHash {
		return false
	}
	s.accountHash, s.foldedRSN = "", ""
	return true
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
