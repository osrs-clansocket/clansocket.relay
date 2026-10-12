package registries

import (
	"sync"
	"sync/atomic"

	"clansocket-go-app/internal/ingest/types"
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

	Consumer string
}

func (s *Subscription) End() {
	s.endOnce.Do(func() { close(s.ended) })
}

func (s *Subscription) Ended() <-chan struct{} {
	return s.ended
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

func (s *Subscription) accepts(eventType string) bool {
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

type Subscribers struct {
	mu      sync.RWMutex
	byClan  map[string]map[string]*Subscription
	dropped atomic.Uint64
}

func NewSubscribers() *Subscribers {
	return &Subscribers{byClan: make(map[string]map[string]*Subscription)}
}

func (s *Subscribers) Subscribe(sub *Subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byClan[sub.ClanID] == nil {
		s.byClan[sub.ClanID] = make(map[string]*Subscription)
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
	matched := make([]*Subscription, 0)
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
}

func (s *Subscribers) Census() SubscriberCensus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	census := SubscriberCensus{Clans: len(s.byClan)}
	consumers := make(map[string]struct{})
	for _, subs := range s.byClan {
		census.Streams += len(subs)
		for _, sub := range subs {
			consumers[sub.Consumer] = struct{}{}
		}
	}
	census.Consumers = len(consumers)
	return census
}

func (s *Subscribers) Dropped() uint64 {
	return s.dropped.Load()
}

func (s *Subscribers) Forward(t types.Tagged) {
	s.mu.RLock()
	matched := make([]*Subscription, 0, len(s.byClan[t.ClanID]))
	for _, sub := range s.byClan[t.ClanID] {
		if sub.accepts(t.EventType) {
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
