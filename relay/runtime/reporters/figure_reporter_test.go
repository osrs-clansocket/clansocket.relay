package reporters

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/counters"
	"relay/runtime/registries"
	"relay/runtime/signals"
	"relay/runtime/state"
)

var declaredKeys = map[string][]string{
	"":        {"health", "latency", "live", "mix", "process", "relay", "schema", "totals"},
	"relay":   {"builtAt", "commit", "contractSha256", "goVersion", "grantLifetimeSeconds", "limits", "protocolVersion", "serverTimeMs", "signingKey", "signingKeyFingerprint", "startedAtMs", "version"},
	"live":    {"bytesInPerSecond", "bytesOutPerSecond", "clansLive", "clansStreamed", "consumersOnline", "eventsInPerSecond", "eventsOutPerSecond", "playersStreamed", "pluginsAuthenticated", "pluginsOnline", "revocationsHeld", "streamsOpen"},
	"totals":  {"bytesIn", "bytesOut", "claims", "commandFramesSent", "commandRequests", "commands", "dataRequests", "eventsAccepted", "eventsDelivered", "playerClaims", "pluginAuthentications", "pluginConnections", "revokes", "streamAuthentications", "streamConnections", "streamsRevoked", "verifies"},
	"latency": {"pluginPingP50Ms", "pluginPingP95Ms", "pluginPingP99Ms", "pluginSessionP50Seconds", "streamPingP50Ms", "streamPingP95Ms", "streamPingP99Ms", "streamSessionP50Seconds"},
	"health":  {"dedupRatio", "deliveryRatio", "duplicates", "fanOutRatio", "identityTimeouts", "pluginDisconnects", "protocolRefusals", "refusals", "slowConsumerDrops", "streamAuthFailures", "streamDisconnects", "throttled"},
	"process": {"gcCycles", "gcPauseMs", "goroutines", "heapBytes", "memoryBytes", "openFiles"},
}

type fixture struct {
	reporter    *Reporter
	batches     *counters.Batch
	sockets     *counters.Socket
	streams     *counters.Subscriber
	consents    *counters.Consent
	commands    *counters.Command
	sessions    *registries.Sessions
	subscribers *registries.Subscribers
}

func newFixture() *fixture {
	pulse := signals.NewPulse()
	f := &fixture{
		batches:     counters.NewBatch(pulse, []string{"xp_gained", "identity"}),
		sockets:     counters.NewSocket(pulse),
		streams:     counters.NewSubscriber(pulse),
		consents:    counters.NewConsent(pulse),
		commands:    counters.NewCommand(pulse),
		sessions:    registries.NewSessions(),
		subscribers: registries.NewSubscribers(),
	}
	f.reporter = New(Sources{
		Facts:       types.RelayFacts{Version: "test"},
		Batches:     f.batches,
		Sockets:     f.sockets,
		Streams:     f.streams,
		Consents:    f.consents,
		Commands:    f.commands,
		Sessions:    f.sessions,
		Subscribers: f.subscribers,
		Revocations: state.NewRevocations(),
	})
	return f
}

func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("the snapshot part is not a json object: %v", err)
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestSnapshotKeysMatchTheDeclaredSchema(t *testing.T) {
	data, err := json.Marshal(newFixture().reporter.Snapshot(time.Now()))
	if err != nil {
		t.Fatalf("the snapshot does not marshal: %v", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatalf("the snapshot is not a json object: %v", err)
	}
	for group, want := range declaredKeys {
		raw := json.RawMessage(data)
		if group != "" {
			raw = top[group]
		}
		if got := keysOf(t, raw); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("group %q carries %v, want %v", group, got, want)
		}
	}
	if string(top["schema"]) != "1" {
		t.Errorf("the snapshot schema is %s, want 1", top["schema"])
	}
}

func repeat(times int, act func()) {
	for range times {
		act()
	}
}

func pinged(now time.Time, low, middle, high time.Duration, ping func(time.Duration, time.Time)) {
	repeat(90, func() { ping(low, now) })
	repeat(7, func() { ping(middle, now) })
	repeat(3, func() { ping(high, now) })
}

func TestSnapshotCarriesEachReadingUnderItsOwnName(t *testing.T) {
	f := newFixture()
	now := time.Now()
	repeat(13, f.sockets.Opened)
	repeat(12, f.sockets.Authenticated)
	f.sockets.Received(500, now)
	f.sockets.Sent(70, now)
	repeat(10, func() { f.sockets.Closed(constants.CauseIdentityTimeout, 30*time.Second) })
	repeat(11, func() { f.sockets.Closed(constants.CauseProtocolMismatch, 30*time.Second) })
	pinged(now, 500*time.Microsecond, 15*time.Millisecond, 150*time.Millisecond, f.sockets.Pinged)
	repeat(5, f.streams.Opened)
	repeat(4, f.streams.Authenticated)
	f.streams.Received(9, now)
	f.streams.Sent(800, now)
	repeat(6, func() { f.streams.Delivered(now) })
	f.streams.Closed(constants.CauseIdentityTimeout, 2000*time.Second)
	pinged(now, 4*time.Millisecond, 40*time.Millisecond, 400*time.Millisecond, f.streams.Pinged)
	repeat(3, func() { f.batches.Accepted("xp_gained", now) })
	f.batches.Duplicate()
	repeat(7, f.batches.Throttled)

	snap := f.reporter.Snapshot(now)
	counts := []uint64{
		snap.Totals.PluginConnections, snap.Totals.PluginAuthentications, snap.Totals.StreamConnections, snap.Totals.StreamAuthentications,
		snap.Totals.EventsAccepted, snap.Totals.EventsDelivered, snap.Totals.BytesIn, snap.Totals.BytesOut,
		snap.Health.Duplicates, snap.Health.Throttled, snap.Health.ProtocolRefusals, snap.Health.IdentityTimeouts,
	}
	if want := []uint64{13, 12, 5, 4, 3, 6, 509, 870, 1, 7, 11, 10}; !slices.Equal(counts, want) {
		t.Errorf("the counts read %v, want %v", counts, want)
	}
	l, h := snap.Latency, snap.Health
	read := []float64{
		*l.PluginPingP50Ms, *l.PluginPingP95Ms, *l.PluginPingP99Ms, *l.StreamPingP50Ms, *l.StreamPingP95Ms, *l.StreamPingP99Ms,
		*l.PluginSessionP50Second, *l.StreamSessionP50Second, *h.DedupRatio, *h.DeliveryRatio, *h.FanOutRatio,
	}
	if want := []float64{1, 20, 150, 5, 50, 400, 60, 3600, 0.25, 1, 2}; !slices.Equal(read, want) {
		t.Errorf("the latencies and ratios read %v, want %v", read, want)
	}
}

const (
	probeClan    = "PrivacyProbeClan"
	probeRSN     = "ProbeRsn"
	probeAccount = "probehash"
)

func driveProbeClan(f *fixture, now time.Time) {
	sess := &state.Session{ID: "probe-session", OpenedAt: now}
	sess.SetAccount(probeAccount, probeRSN)
	sess.Identity = types.Identity{AccountHash: probeAccount, RSN: probeRSN, ClanName: probeClan, LoggedIn: true, ObservedAt: now.UnixMilli()}
	sess.MarkAuthenticated()
	sess.SetClan(rules.FoldClan(probeClan), true)
	f.sessions.Open(sess)

	sub := state.NewSubscription("probe-stream", rules.FoldClan(probeClan), nil, 4)
	sub.Consumer = probeAccount
	f.subscribers.Subscribe(sub)
	f.subscribers.Forward(types.Tagged{ClanID: rules.FoldClan(probeClan), AccountHash: probeAccount, EventType: probeClan, Body: json.RawMessage(`{"rsn":"` + probeRSN + `"}`)})

	f.sockets.Opened()
	f.sockets.Received(512, now)
	f.batches.Accepted("xp_gained", now)
	f.batches.Accepted(probeClan, now)
	f.streams.AuthFailed(constants.AuthFailInvalidGrant)
	f.streams.Delivered(now)
	f.consents.Claim(rules.OutcomeOK)
	f.commands.Sent("broadcast", 1)
}

func TestSnapshotNamesNoClanMemberOrAccount(t *testing.T) {
	f := newFixture()
	now := time.Now()
	driveProbeClan(f, now)

	data, err := json.Marshal(f.reporter.Snapshot(now))
	if err != nil {
		t.Fatalf("the snapshot does not marshal: %v", err)
	}
	folded := strings.ToLower(string(data))
	for _, probe := range []string{probeClan, probeRSN, probeAccount, rules.FoldClan(probeClan)} {
		if strings.Contains(folded, strings.ToLower(probe)) {
			t.Errorf("the snapshot carries %q: %s", probe, data)
		}
	}

	var snap types.Stats
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("the snapshot does not parse: %v", err)
	}
	if snap.Live.ClansLive != 1 || snap.Live.ClansStreamed != 1 || snap.Live.ConsumersOnline != 1 {
		t.Errorf("the probe clan counts as live %d, streamed %d, consumers %d, want 1 each", snap.Live.ClansLive, snap.Live.ClansStreamed, snap.Live.ConsumersOnline)
	}
	if snap.Mix[counters.OtherEventType] != 1 {
		t.Errorf("an undeclared event type counted as %v, want one under other", snap.Mix)
	}
}
