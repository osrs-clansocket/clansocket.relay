package types

const StatsSchema = 1

type Stats struct {
	Schema  int               `json:"schema" desc:"payload schema version; fields are only ever added"`
	Relay   RelayFacts        `json:"relay" desc:"what this relay is and how it is configured"`
	Live    LiveFigures       `json:"live" desc:"the relay at this moment"`
	Totals  Totals            `json:"totals" desc:"counts since the relay started"`
	Latency Latency           `json:"latency" desc:"round trips and session lengths"`
	Health  Health            `json:"health" desc:"refusals, drops and disconnects"`
	Mix     map[string]uint64 `json:"mix" desc:"accepted events per plugin event type, relay-wide; unknown types count as other"`
	Process Process           `json:"process" desc:"the relay process"`
}

type RelayFacts struct {
	Version               string `json:"version" desc:"release version"`
	Commit                string `json:"commit" desc:"source revision"`
	BuiltAt               string `json:"builtAt" desc:"source revision time"`
	GoVersion             string `json:"goVersion" desc:"Go toolchain"`
	ProtocolVersion       int    `json:"protocolVersion" desc:"plugin protocol version"`
	ContractSha256        string `json:"contractSha256" desc:"sha256 of the generated wire contract"`
	StartedAtMs           int64  `json:"startedAtMs" desc:"start of the relay, kept across a handover, unix ms"`
	ServerTimeMs          int64  `json:"serverTimeMs" desc:"time of this snapshot, unix ms"`
	SigningKey            string `json:"signingKey" desc:"grant signing public key, base64url ed25519"`
	SigningKeyFingerprint string `json:"signingKeyFingerprint" desc:"sha256 of the signing public key, hex"`
	GrantLifetimeSeconds  int64  `json:"grantLifetimeSeconds" desc:"lifetime of a claimed grant"`
	Limits                Limits `json:"limits" desc:"operating limits"`
}

type Limits struct {
	IdentityFreshnessSeconds  int64   `json:"identityFreshnessSeconds" desc:"age after which a plugin must identify again"`
	UnauthedBurst             float64 `json:"unauthedBurst" desc:"frames an unidentified socket may send at once"`
	UnauthedRefillPerSecond   float64 `json:"unauthedRefillPerSecond" desc:"frame refill rate before identity"`
	AuthedBurst               float64 `json:"authedBurst" desc:"frames an identified socket may send at once"`
	AuthedRefillPerSecond     float64 `json:"authedRefillPerSecond" desc:"frame refill rate after identity"`
	SocketsPerAccount         int     `json:"socketsPerAccount" desc:"plugin sockets one account may hold"`
	PluginFrameBytesMax       int64   `json:"pluginFrameBytesMax" desc:"largest plugin frame"`
	StreamFrameBytesMax       int64   `json:"streamFrameBytesMax" desc:"largest consumer stream frame"`
	StreamBufferEvents        int     `json:"streamBufferEvents" desc:"events held for a slow stream before drops"`
	IdentityTimeoutSeconds    int64   `json:"identityTimeoutSeconds" desc:"time a plugin has to identify"`
	PluginPingIntervalSeconds int64   `json:"pluginPingIntervalSeconds" desc:"plugin ping interval"`
	PluginPongTimeoutSeconds  int64   `json:"pluginPongTimeoutSeconds" desc:"plugin pong deadline"`
	StreamAuthTimeoutSeconds  int64   `json:"streamAuthTimeoutSeconds" desc:"time a stream has to prove its grant"`
	StreamPingIntervalSeconds int64   `json:"streamPingIntervalSeconds" desc:"stream ping interval"`
	StreamPongTimeoutSeconds  int64   `json:"streamPongTimeoutSeconds" desc:"stream pong deadline"`
	ConsentWaitSeconds        int64   `json:"consentWaitSeconds" desc:"time a claim, verify or data request prompt waits for the player"`
	UpgradeBurst              float64 `json:"upgradeBurst" desc:"plugin connections one address may open at once"`
	UpgradeRefillPerSecond    float64 `json:"upgradeRefillPerSecond" desc:"plugin connection refill rate per address"`
	ConsentBurst              float64 `json:"consentBurst" desc:"prompts one clan, or one member for a data request, may receive at once"`
	ConsentRefillPerSecond    float64 `json:"consentRefillPerSecond" desc:"prompt refill rate per clan and per member"`
	PromptBurst               float64 `json:"promptBurst" desc:"claim and verify prompts one address may send at once to one clan or player"`
	PromptRefillPerSecond     float64 `json:"promptRefillPerSecond" desc:"claim and verify prompt refill rate per address and clan or player"`
	DataRequestSecondsMax     int64   `json:"dataRequestSecondsMax" desc:"longest wait for a snapshot, or longest window, of one data request"`
	DataRequestBytesMax       int64   `json:"dataRequestBytesMax" desc:"event bytes one data request collects before it answers"`
}

type LiveFigures struct {
	PluginsOnline        int     `json:"pluginsOnline" desc:"plugins connected at this moment, with and without an identity"`
	PluginsAuthenticated int     `json:"pluginsAuthenticated" desc:"connected plugins whose game client reported a player"`
	StreamsOpen          int     `json:"streamsOpen" desc:"open consumer streams"`
	ConsumersOnline      int     `json:"consumersOnline" desc:"distinct consumer keys holding a stream"`
	ClansLive            int     `json:"clansLive" desc:"clans with at least one identified plugin, as a count"`
	ClansStreamed        int     `json:"clansStreamed" desc:"clans with at least one open stream, as a count"`
	PlayersStreamed      int     `json:"playersStreamed" desc:"players with at least one open stream of their own, as a count"`
	RevocationsHeld      int     `json:"revocationsHeld" desc:"revoked grants held until their expiry"`
	EventsInPerSecond    float64 `json:"eventsInPerSecond" desc:"events accepted per second, 10 s window"`
	EventsOutPerSecond   float64 `json:"eventsOutPerSecond" desc:"events delivered per second, 10 s window"`
	BytesInPerSecond     float64 `json:"bytesInPerSecond" desc:"bytes received per second, 10 s window"`
	BytesOutPerSecond    float64 `json:"bytesOutPerSecond" desc:"bytes sent per second, 10 s window"`
}

type Totals struct {
	PluginConnections     uint64            `json:"pluginConnections" desc:"connections plugins opened; a client that connects again counts again"`
	PluginAuthentications uint64            `json:"pluginAuthentications" desc:"plugin connections that reported a player"`
	StreamConnections     uint64            `json:"streamConnections" desc:"streams services opened; a service that connects again counts again"`
	StreamAuthentications uint64            `json:"streamAuthentications" desc:"streams that proved their grant"`
	EventsAccepted        uint64            `json:"eventsAccepted" desc:"plugin events accepted"`
	EventsDelivered       uint64            `json:"eventsDelivered" desc:"event frames written to consumer streams"`
	BytesIn               uint64            `json:"bytesIn" desc:"bytes received from plugins and consumers"`
	BytesOut              uint64            `json:"bytesOut" desc:"bytes sent to plugins and consumers"`
	Claims                map[string]uint64 `json:"claims" desc:"clan claims by outcome"`
	PlayerClaims          map[string]uint64 `json:"playerClaims" desc:"requests for one player's own data by outcome"`
	Verifies              map[string]uint64 `json:"verifies" desc:"name verifications by outcome"`
	DataRequests          map[string]uint64 `json:"dataRequests" desc:"one-time member data requests by outcome"`
	CommandRequests       map[string]uint64 `json:"commandRequests" desc:"command requests by outcome"`
	Commands              map[string]uint64 `json:"commands" desc:"accepted commands by type"`
	CommandFramesSent     uint64            `json:"commandFramesSent" desc:"command frames written to plugin sockets"`
	Revokes               map[string]uint64 `json:"revokes" desc:"revoke requests by outcome"`
	StreamsRevoked        uint64            `json:"streamsRevoked" desc:"streams closed by a revoke"`
}

type Latency struct {
	PluginPingP50Ms        *float64 `json:"pluginPingP50Ms" desc:"plugin ping round trip, median bucket bound; null before the first ping"`
	PluginPingP95Ms        *float64 `json:"pluginPingP95Ms" desc:"plugin ping round trip, 95th percentile bucket bound; null before the first ping"`
	PluginPingP99Ms        *float64 `json:"pluginPingP99Ms" desc:"plugin ping round trip, 99th percentile bucket bound; null before the first ping"`
	StreamPingP50Ms        *float64 `json:"streamPingP50Ms" desc:"stream ping round trip, median bucket bound; null before the first pong"`
	StreamPingP95Ms        *float64 `json:"streamPingP95Ms" desc:"stream ping round trip, 95th percentile bucket bound; null before the first pong"`
	StreamPingP99Ms        *float64 `json:"streamPingP99Ms" desc:"stream ping round trip, 99th percentile bucket bound; null before the first pong"`
	PluginSessionP50Second *float64 `json:"pluginSessionP50Seconds" desc:"closed plugin session length, median bucket bound; null before the first close"`
	StreamSessionP50Second *float64 `json:"streamSessionP50Seconds" desc:"closed stream length, median bucket bound; null before the first close"`
}

type Health struct {
	Refusals           map[string]uint64 `json:"refusals" desc:"plugin telemetry refused, by reason"`
	PluginDisconnects  map[string]uint64 `json:"pluginDisconnects" desc:"plugin sockets closed, by cause"`
	StreamDisconnects  map[string]uint64 `json:"streamDisconnects" desc:"consumer streams closed, by cause"`
	StreamAuthFailures map[string]uint64 `json:"streamAuthFailures" desc:"stream handshakes refused, by reason"`
	Duplicates         uint64            `json:"duplicates" desc:"replayed batches and repeated snapshots dropped"`
	Throttled          uint64            `json:"throttled" desc:"frames refused by a rate limit"`
	SlowConsumerDrops  uint64            `json:"slowConsumerDrops" desc:"events dropped for a full stream buffer"`
	ProtocolRefusals   uint64            `json:"protocolRefusals" desc:"plugins refused for another protocol version"`
	IdentityTimeouts   uint64            `json:"identityTimeouts" desc:"plugin connections closed with no player reported in time, as at the login screen or with no clan"`
	DedupRatio         *float64          `json:"dedupRatio" desc:"duplicates over accepted plus duplicates; null before the first event"`
	DeliveryRatio      *float64          `json:"deliveryRatio" desc:"delivered over delivered plus dropped; null before the first delivery"`
	FanOutRatio        *float64          `json:"fanOutRatio" desc:"events delivered per event accepted; null before the first event"`
}

type Process struct {
	MemoryBytes uint64  `json:"memoryBytes" desc:"memory obtained from the system"`
	HeapBytes   uint64  `json:"heapBytes" desc:"live heap"`
	Goroutines  int     `json:"goroutines" desc:"running goroutines"`
	GCCycles    uint32  `json:"gcCycles" desc:"completed garbage collections"`
	GCPauseMs   float64 `json:"gcPauseMs" desc:"last garbage collection pause"`
	OpenFiles   int     `json:"openFiles" desc:"open file descriptors"`
}

type SocketReading struct {
	Connections       uint64
	Authenticated     uint64
	Disconnects       map[string]uint64
	BytesIn           uint64
	BytesOut          uint64
	BytesInPerSecond  float64
	BytesOutPerSecond float64
	PingP50Ms         *float64
	PingP95Ms         *float64
	PingP99Ms         *float64
	SessionP50Second  *float64
}

type SubscriberReading struct {
	SocketReading
	AuthFailures    map[string]uint64
	EventsDelivered uint64
	EventsPerSecond float64
}

type ConsentReading struct {
	Claims       map[string]uint64
	PlayerClaims map[string]uint64
	Verifies     map[string]uint64
	DataRequests map[string]uint64
}

type BatchReading struct {
	Accepted        map[string]uint64
	Refused         map[string]uint64
	EventsAccepted  uint64
	EventsPerSecond float64
	Duplicates      uint64
	Throttled       uint64
}

type CommandReading struct {
	Requests       map[string]uint64
	ByType         map[string]uint64
	Revokes        map[string]uint64
	FramesSent     uint64
	StreamsRevoked uint64
}
