package registries

import (
	"sync"
	"sync/atomic"

	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

type Subscribers struct {
	mu      sync.RWMutex
	byClan  map[string]map[string]*state.Subscription
	dropped atomic.Uint64
}

func NewSubscribers() *Subscribers {
	return &Subscribers{byClan: make(map[string]map[string]*state.Subscription)}
}

func (s *Subscribers) Subscribe(sub *state.Subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byClan[sub.ClanID] == nil {
		s.byClan[sub.ClanID] = make(map[string]*state.Subscription)
	}
	s.byClan[sub.ClanID][sub.ID] = sub
}

func (s *Subscribers) Unsubscribe(clanID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subs := s.byClan[clanID]
	if subs == nil {
		return
	}
	delete(subs, id)
	if len(subs) == 0 {
		delete(s.byClan, clanID)
	}
}

func (s *Subscribers) EndGrant(clanID, grantID string) int {
	s.mu.RLock()
	matched := make([]*state.Subscription, 0)
	for _, sub := range s.byClan[clanID] {
		if sub.GrantID == grantID {
			matched = append(matched, sub)
		}
	}
	s.mu.RUnlock()

	for _, sub := range matched {
		sub.End()
	}
	return len(matched)
}

func (s *Subscribers) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	total := 0
	for _, subs := range s.byClan {
		total += len(subs)
	}
	return total
}

type SubscriberCensus struct {
	Streams   int
	Consumers int
	Clans     int
	Players   int
}

func (s *Subscribers) Census() SubscriberCensus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var census SubscriberCensus
	consumers := make(map[string]struct{})
	for key, subs := range s.byClan {
		if rules.IsPlayerKey(key) {
			census.Players++
		} else {
			census.Clans++
		}
		census.Streams += len(subs)
		for _, sub := range subs {
			consumers[sub.Consumer] = struct{}{}
		}
	}
	census.Consumers = len(consumers)
	return census
}

func (s *Subscribers) TakeDropped(held uint64) {
	s.dropped.Add(held)
}

func (s *Subscribers) Dropped() uint64 {
	return s.dropped.Load()
}

func (s *Subscribers) Forward(t types.Tagged) {
	ofPlayer := rules.IsPlayerKey(t.ClanID)
	s.mu.RLock()
	matched := make([]*state.Subscription, 0, len(s.byClan[t.ClanID]))
	for _, sub := range s.byClan[t.ClanID] {
		if (!ofPlayer || t.Grants[sub.GrantID]) && sub.Accepts(t.EventType) {
			matched = append(matched, sub)
		}
	}
	s.mu.RUnlock()

	for _, sub := range matched {
		select {
		case sub.Out <- t:
		default:
			s.dropped.Add(1)
		}
	}
}
