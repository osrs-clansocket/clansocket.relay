package reporters

import (
	"encoding/json"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/types"
)

func filled() *fixture {
	f := newFixture()
	now := time.Now()
	f.reporter.started.Store(42)
	for _, cause := range []constants.Cause{constants.CauseProtocolMismatch, constants.CauseIdentityTimeout, constants.CauseConnectionLost} {
		f.sockets.Closed(cause, time.Minute)
	}
	f.streams.Closed(constants.CauseConnectionLost, time.Hour)
	f.sockets.Opened()
	f.streams.Opened()
	f.sockets.Authenticated()
	f.streams.Authenticated()
	f.sockets.Received(100, now)
	f.streams.Sent(300, now)
	f.sockets.Pinged(20*time.Millisecond, now)
	f.streams.Pinged(90*time.Millisecond, now)
	f.streams.AuthFailed("planted")
	f.streams.Delivered(now)
	f.batches.Accepted("xp_gained", now)
	f.batches.Refused("planted")
	f.batches.Duplicate()
	f.batches.Throttled()
	f.consents.Claim("planted")
	f.consents.PlayerClaim("planted")
	f.consents.Verify("planted")
	f.consents.DataRequest("planted")
	f.commands.Request("planted")
	f.commands.Revoke("planted")
	f.commands.Sent("planted", 3)
	f.commands.Closed(2)
	f.subscribers.TakeDropped(1)
	return f
}

func counted(t *testing.T, f *fixture) map[string]map[string]any {
	t.Helper()
	snapshot := f.reporter.Snapshot(time.Now())
	text, err := json.Marshal(map[string]any{
		"totals": snapshot.Totals, "latency": snapshot.Latency, "health": snapshot.Health, "mix": snapshot.Mix,
		"relay": map[string]int64{"startedAtMs": snapshot.Relay.StartedAtMs},
	})
	if err != nil {
		t.Fatal(err)
	}
	var read map[string]map[string]any
	if err := json.Unmarshal(text, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestTheNextRelayCountsOnFromTheFormerOne(t *testing.T) {
	former := filled()
	wanted := counted(t, former)
	for part, figures := range wanted {
		for name, figure := range figures {
			held, isMap := figure.(map[string]any)
			if figure == nil || figure == float64(0) || isMap && len(held) == 0 {
				t.Fatalf("%s.%s holds nothing, and the comparison would not see it", part, name)
			}
		}
	}

	text, err := json.Marshal(former.reporter.Figures())
	if err != nil {
		t.Fatal(err)
	}
	var passed types.RelayFigures
	if err := json.Unmarshal(text, &passed); err != nil {
		t.Fatal(err)
	}
	next := newFixture()
	next.reporter.Take(passed)
	got := counted(t, next)
	for part, figures := range wanted {
		for name, figure := range figures {
			want, _ := json.Marshal(figure)
			if have, _ := json.Marshal(got[part][name]); string(have) != string(want) {
				t.Errorf("%s.%s is %s after the handover, want %s", part, name, have, want)
			}
		}
	}
	next.batches.Duplicate()
	if next.reporter.Snapshot(time.Now()).Health.Duplicates != 2 {
		t.Error("the next relay counts from anew")
	}
}
