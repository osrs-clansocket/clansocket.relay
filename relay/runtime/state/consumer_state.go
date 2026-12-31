package state

import (
	"maps"
	"slices"
	"sync"
	"time"

	"relay/core/types"
)

type Subscription struct {
	ID      string
	ClanID  string
	GrantID string
	Out     chan types.Tagged

	mu      sync.RWMutex
	granted map[string]struct{}
	filter  map[string]struct{}
	ended   chan struct{}
	endOnce sync.Once

	Consumer  string
	OpenedAt  time.Time
	ExpiresAt int64
}

func SubscriptionOf(held types.SubscriberState, buffer int) *Subscription {
	s := NewSubscription(held.ID, held.ClanID, held.Granted, buffer)
	s.GrantID, s.Consumer, s.OpenedAt, s.ExpiresAt = held.GrantID, held.Consumer, held.OpenedAt, held.ExpiresAt
	s.Subscribe(held.Filter)
	return s
}

func (s *Subscription) State() types.SubscriberState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return types.SubscriberState{
		ID: s.ID, ClanID: s.ClanID, GrantID: s.GrantID, Consumer: s.Consumer, OpenedAt: s.OpenedAt, ExpiresAt: s.ExpiresAt,
		Granted: slices.Sorted(maps.Keys(s.granted)), Filter: slices.Sorted(maps.Keys(s.filter)),
	}
}

func (s *Subscription) End() {
	s.endOnce.Do(func() { close(s.ended) })
}

func (s *Subscription) Ended() <-chan struct{} {
	return s.ended
}

func (s *Subscription) Expiry(now time.Time) (<-chan time.Time, func() bool) {
	if s.ExpiresAt == 0 {
		return nil, func() bool { return false }
	}
	timer := time.NewTimer(time.UnixMilli(s.ExpiresAt).Sub(now))
	return timer.C, timer.Stop
}

func NewSubscription(id, clanID string, streams []string, buffer int) *Subscription {
	return NewSubscriptionTo(id, clanID, streams, make(chan types.Tagged, buffer))
}

func NewSubscriptionTo(id, clanID string, streams []string, out chan types.Tagged) *Subscription {
	return &Subscription{
		ID:      id,
		ClanID:  clanID,
		Out:     out,
		granted: streamSet(streams),
		filter:  make(map[string]struct{}),
		ended:   make(chan struct{}),
	}
}

func (s *Subscription) Subscribe(events []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filter = streamSet(events)
}

func (s *Subscription) Unsubscribe(events []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range events {
		delete(s.filter, e)
	}
}

func (s *Subscription) Accepts(eventType string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.granted) > 0 {
		if _, ok := s.granted[eventType]; !ok {
			return false
		}
	}
	if len(s.filter) > 0 {
		if _, ok := s.filter[eventType]; !ok {
			return false
		}
	}
	return true
}

func streamSet(events []string) map[string]struct{} {
	set := make(map[string]struct{}, len(events))
	for _, e := range events {
		set[e] = struct{}{}
	}
	return set
}
