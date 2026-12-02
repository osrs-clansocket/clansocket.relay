package reporters

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/delivery/counters"
	"clansocket-go-app/internal/delivery/registries"
	"clansocket-go-app/internal/delivery/types"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	ingestcounters "clansocket-go-app/internal/ingest/counters"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	ingesttypes "clansocket-go-app/internal/ingest/types"
)

var declaredKeys = map[string][]string{
	"":        {"health", "latency", "live", "mix", "process", "relay", "schema", "totals"},
	"relay":   {"builtAt", "commit", "contractSha256", "goVersion", "grantLifetimeSeconds", "limits", "protocolVersion", "serverTimeMs", "signingKey", "signingKeyFingerprint", "startedAtMs", "version"},
	"live":    {"bytesInPerSecond", "bytesOutPerSecond", "clansLive", "clansStreamed", "consumersOnline", "eventsInPerSecond", "eventsOutPerSecond", "pluginsAuthenticated", "pluginsOnline", "revocationsHeld", "streamsOpen"},
	"totals":  {"bytesIn", "bytesOut", "claims", "commandFramesSent", "commandRequests", "commands", "dataRequests", "eventsAccepted", "eventsDelivered", "pluginAuthentications", "pluginConnections", "revokes", "streamAuthentications", "streamConnections", "streamsRevoked", "verifies"},
	"latency": {"pluginPingP50Ms", "pluginPingP95Ms", "pluginPingP99Ms", "pluginSessionP50Seconds", "streamPingP50Ms", "streamPingP95Ms", "streamPingP99Ms", "streamSessionP50Seconds"},
	"health":  {"dedupRatio", "deliveryRatio", "duplicates", "fanOutRatio", "identityTimeouts", "pluginDisconnects", "protocolRefusals", "refusals", "slowConsumerDrops", "streamAuthFailures", "streamDisconnects", "throttled"},
	"process": {"gcCycles", "gcPauseMs", "goroutines", "heapBytes", "memoryBytes", "openFiles"},
}

type fixture struct {
	reporter    *Reporter
	batches     *ingestcounters.Batch
	sockets     *ingestcounters.Socket
	streams     *counters.Subscriber
	consents    *counters.Consent
	commands    *counters.Command
	sessions    *ingeststores.Sessions
	subscribers *registries.Subscribers
}

func newFixture() *fixture {
	pulse := ingestcounters.NewPulse()
	f := &fixture{
		batches:     ingestcounters.NewBatch(pulse, []string{"xp_gained", "identity"}),
		sockets:     ingestcounters.NewSocket(pulse),
		streams:     counters.NewSubscriber(pulse),
		consents:    counters.NewConsent(pulse),
		commands:    counters.NewCommand(pulse),
		sessions:    ingeststores.NewSessions(),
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
		Revocations: identitystores.NewRevocations(),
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

const (
	probeClan    = "PrivacyProbeClan"
	probeRSN     = "ProbeRsn"
	probeAccount = "probehash"
)

func driveProbeClan(f *fixture, now time.Time) {
	sess := &ingeststores.Session{ID: "probe-session", OpenedAt: now}
	sess.SetAccount(probeAccount, probeRSN)
	sess.Identity = ingesttypes.Identity{AccountHash: probeAccount, RSN: probeRSN, ClanName: probeClan, LoggedIn: true, ObservedAt: now.UnixMilli()}
	sess.MarkAuthenticated()
	sess.SetClan(ingesttypes.FoldClan(probeClan), true)
	f.sessions.Open(sess)

	sub := registries.NewSubscription("probe-stream", ingesttypes.FoldClan(probeClan), nil, 4)
	sub.Consumer = probeAccount
	f.subscribers.Subscribe(sub)
	f.subscribers.Forward(ingesttypes.Tagged{ClanID: ingesttypes.FoldClan(probeClan), AccountHash: probeAccount, EventType: probeClan, Body: json.RawMessage(`{"rsn":"` + probeRSN + `"}`)})

	f.sockets.Opened()
	f.sockets.Received(512, now)
	f.batches.Accepted("xp_gained", now)
	f.batches.Accepted(probeClan, now)
	f.streams.AuthFailed(constants.AuthFailInvalidGrant)
	f.streams.Delivered(now)
	f.consents.Claim(counters.OutcomeOK)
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
	for _, probe := range []string{probeClan, probeRSN, probeAccount, ingesttypes.FoldClan(probeClan)} {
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
	if snap.Mix[ingestcounters.OtherEventType] != 1 {
		t.Errorf("an undeclared event type counted as %v, want one under other", snap.Mix)
	}
}
