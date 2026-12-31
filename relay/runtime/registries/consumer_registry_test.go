package registries

import (
	"fmt"
	"testing"

	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/state"
)

func tagged(clanID, eventType string) types.Tagged {
	return types.Tagged{ClanID: clanID, EventType: eventType, ReceivedAt: 1}
}

func TestForwardReachesOnlyTheTaggedClan(t *testing.T) {
	subs := NewSubscribers()
	a := state.NewSubscription("a", "clan-1", nil, 4)
	b := state.NewSubscription("b", "clan-2", nil, 4)
	subs.Subscribe(a)
	subs.Subscribe(b)

	subs.Forward(tagged("clan-1", "loot"))

	if len(a.Out) != 1 {
		t.Fatalf("the clan's own subscriber received %d, want 1", len(a.Out))
	}
	if len(b.Out) != 0 {
		t.Fatalf("a subscriber on another clan received %d, want 0", len(b.Out))
	}
}

func TestAPlayersEventReachesOnlyTheAllowedStream(t *testing.T) {
	subs := NewSubscribers()
	key := rules.PlayerKey("7")
	allowed := state.NewSubscription("a", key, nil, 4)
	allowed.GrantID, allowed.Consumer = "grant-1", "site"
	ended := state.NewSubscription("b", key, nil, 4)
	ended.GrantID, ended.Consumer = "grant-2", "site"
	clan := state.NewSubscription("c", "clan-1", nil, 4)
	clan.Consumer = "site"
	for _, sub := range []*state.Subscription{allowed, ended, clan} {
		subs.Subscribe(sub)
	}

	subs.Forward(types.Tagged{ClanID: key, AccountHash: "7", EventType: "loot", Grants: map[string]bool{"grant-1": true}})
	subs.Forward(types.Tagged{ClanID: key, AccountHash: "7", EventType: "loot"})

	if len(allowed.Out) != 1 || len(ended.Out) != 0 || len(clan.Out) != 0 {
		t.Errorf("the streams hold %d, %d and %d events, want 1, 0 and 0", len(allowed.Out), len(ended.Out), len(clan.Out))
	}
	if census := subs.Census(); census.Streams != 3 || census.Clans != 1 || census.Players != 1 || census.Consumers != 1 {
		t.Errorf("the census reads %+v, want 3 streams, 1 clan, 1 player and 1 consumer", census)
	}
}

func TestForwardHonoursGrantedStreams(t *testing.T) {
	subs := NewSubscribers()
	narrow := state.NewSubscription("narrow", "clan-1", []string{"xp"}, 4)
	subs.Subscribe(narrow)

	subs.Forward(tagged("clan-1", "loot"))
	if len(narrow.Out) != 0 {
		t.Fatalf("a stream the subscriber was not granted was delivered")
	}

	subs.Forward(tagged("clan-1", "xp"))
	if len(narrow.Out) != 1 {
		t.Fatalf("a granted stream was not delivered")
	}
}

func TestEmptyStreamSetGrantsEveryStream(t *testing.T) {
	subs := NewSubscribers()
	all := state.NewSubscription("all", "clan-1", nil, 8)
	subs.Subscribe(all)

	for _, stream := range []string{"loot", "xp", "clan_chat", "anything"} {
		subs.Forward(tagged("clan-1", stream))
	}
	if len(all.Out) != 4 {
		t.Fatalf("an empty stream set delivered %d of 4 streams", len(all.Out))
	}
}

func TestFullSubscriberDropsRatherThanBlocks(t *testing.T) {
	subs := NewSubscribers()
	slow := state.NewSubscription("slow", "clan-1", nil, 1)
	subs.Subscribe(slow)

	for i := 0; i < 3; i++ {
		subs.Forward(tagged("clan-1", "loot"))
	}

	if len(slow.Out) != 1 {
		t.Fatalf("the bounded channel holds %d, want its capacity of 1", len(slow.Out))
	}
	if subs.Dropped() != 2 {
		t.Fatalf("dropped %d payloads, want 2", subs.Dropped())
	}
}

func TestEachEventIsDeliveredOrCountedWhileStreamsComeAndGo(t *testing.T) {
	const workers, rounds, room = 8, 50, 100
	subs := NewSubscribers()
	stays := state.NewSubscription("stays", "clan-1", nil, room)
	subs.Subscribe(stays)

	sideBySide(workers, func(worker int) {
		for round := range rounds {
			passing := state.NewSubscription(fmt.Sprintf("%d-%d", worker, round), "clan-2", nil, workers*rounds)
			passing.GrantID = passing.ID
			subs.Subscribe(passing)
			subs.Forward(tagged("clan-1", "loot"))
			subs.Forward(tagged("clan-2", "loot"))
			passing.Subscribe([]string{"xp"})
			subs.Census()
			subs.EndGrant("clan-2", passing.GrantID)
			subs.Unsubscribe("clan-2", passing.ID)
		}
	})

	if len(stays.Out) != room || subs.Dropped() != workers*rounds-room {
		t.Fatalf("%d delivered and %d dropped, want %d and %d", len(stays.Out), subs.Dropped(), room, workers*rounds-room)
	}
	if subs.Count() != 1 {
		t.Fatalf("%d streams stand after each passing one left, want 1", subs.Count())
	}
}

func TestOneSlowSubscriberDoesNotStarveAnother(t *testing.T) {
	subs := NewSubscribers()
	slow := state.NewSubscription("slow", "clan-1", nil, 0)
	fast := state.NewSubscription("fast", "clan-1", nil, 4)
	subs.Subscribe(slow)
	subs.Subscribe(fast)

	subs.Forward(tagged("clan-1", "loot"))

	if len(fast.Out) != 1 {
		t.Fatalf("a live subscriber missed a payload a full peer dropped")
	}
	if subs.Dropped() != 1 {
		t.Fatalf("the full subscriber's drop was not counted: %d", subs.Dropped())
	}
}

func TestRuntimeSubscribeNarrowsThenUnsubscribeReopens(t *testing.T) {
	subs := NewSubscribers()
	sub := state.NewSubscription("a", "clan-1", nil, 8)
	subs.Subscribe(sub)

	sub.Subscribe([]string{"loot"})
	subs.Forward(tagged("clan-1", "loot"))
	subs.Forward(tagged("clan-1", "xp"))
	if len(sub.Out) != 1 {
		t.Fatalf("the runtime filter delivered %d, want 1 (loot only)", len(sub.Out))
	}

	sub.Unsubscribe([]string{"loot"})
	subs.Forward(tagged("clan-1", "xp"))
	if len(sub.Out) != 2 {
		t.Fatalf("clearing the only filtered event did not reopen delivery: %d", len(sub.Out))
	}
}

func TestRuntimeSubscribeCannotWidenBeyondTheGrant(t *testing.T) {
	subs := NewSubscribers()
	sub := state.NewSubscription("a", "clan-1", []string{"xp"}, 8)
	subs.Subscribe(sub)

	sub.Subscribe([]string{"loot", "xp"})

	subs.Forward(tagged("clan-1", "loot"))
	if len(sub.Out) != 0 {
		t.Fatal("a runtime subscribe widened past the granted streams")
	}
	subs.Forward(tagged("clan-1", "xp"))
	if len(sub.Out) != 1 {
		t.Fatal("a granted and filtered stream was not delivered")
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	subs := NewSubscribers()
	a := state.NewSubscription("a", "clan-1", nil, 4)
	subs.Subscribe(a)

	subs.Unsubscribe("clan-1", "a")
	subs.Forward(tagged("clan-1", "loot"))

	if len(a.Out) != 0 {
		t.Fatalf("a payload reached an unsubscribed connection")
	}
	if subs.Count() != 0 {
		t.Fatalf("the table still holds %d subscriptions after unsubscribe", subs.Count())
	}
}

func TestCensusCountsStreamsConsumersAndClans(t *testing.T) {
	subs := NewSubscribers()
	for i, spec := range []struct{ clan, consumer string }{{"clan-1", "key-a"}, {"clan-1", "key-a"}, {"clan-2", "key-b"}} {
		sub := state.NewSubscription(fmt.Sprintf("s-%d", i), spec.clan, nil, 1)
		sub.Consumer = spec.consumer
		subs.Subscribe(sub)
	}

	census := subs.Census()
	if census.Streams != 3 || census.Consumers != 2 || census.Clans != 2 {
		t.Fatalf("the census reads %+v, want 3 streams, 2 consumers, 2 clans", census)
	}
}

func BenchmarkForward(b *testing.B) {
	subs := NewSubscribers()
	for i := 0; i < 4; i++ {
		sub := state.NewSubscription(fmt.Sprintf("sub-%d", i), "clan-1", nil, 1024)
		subs.Subscribe(sub)
		go func() {
			for range sub.Out {
			}
		}()
	}
	payload := tagged("clan-1", "xp_drop")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		subs.Forward(payload)
	}
}

func TestCountSpansEveryClan(t *testing.T) {
	subs := NewSubscribers()
	subs.Subscribe(state.NewSubscription("a", "clan-1", nil, 1))
	subs.Subscribe(state.NewSubscription("b", "clan-1", nil, 1))
	subs.Subscribe(state.NewSubscription("c", "clan-2", nil, 1))

	if subs.Count() != 3 {
		t.Fatalf("count across clans is %d, want 3", subs.Count())
	}
}
