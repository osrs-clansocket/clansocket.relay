package state

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"relay/core/constants"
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
	grants        map[string]bool
	wantsState    bool
	askedStateAt  time.Time
	renews        atomic.Bool
}

func (s *Session) WantState() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wantsState = true
}

func (s *Session) IsStateDue(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.wantsState || now.Sub(s.askedStateAt) < constants.PlayerStateInterval {
		return false
	}
	s.wantsState, s.askedStateAt = false, now
	s.renews.Store(true)
	return true
}

func (s *Session) TakeRenewal() bool {
	return s.renews.Swap(false)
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
		grants: grantSet(held.Grants),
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
		Bucket: s.Bucket.State(), Snapshots: s.Snapshots.State(), Grants: slices.Sorted(maps.Keys(s.grants)),
	}
}

func (s *Session) SetGrants(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allow(grantSet(ids))
}

func (s *Session) AllowGrant(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := maps.Clone(s.grants)
	if next == nil {
		next = make(map[string]bool, 1)
	}
	next[id] = true
	s.allow(next)
}

func (s *Session) allow(next map[string]bool) {
	for id := range next {
		if !s.grants[id] {
			s.Snapshots.Forget()
			break
		}
	}
	s.grants = next
}

func (s *Session) Grants() map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.grants
}

func (s *Session) Allows(grantID string) bool {
	return s.Grants()[grantID]
}

func grantSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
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
