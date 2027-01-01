package types

const StatsSchema = 1

type Stats struct {
	Schema  int               `json:"schema" desc:"payload schema version; fields are only ever added"`
	Relay   RelayFacts        `json:"relay" desc:"-"`
	Live    LiveFigures       `json:"live" desc:"current connections, and rates averaged over the last 10 s"`
	Totals  Totals            `json:"totals" desc:"counts since the relay started, kept across a handover"`
	Latency Latency           `json:"latency" desc:"upper bounds of histogram buckets; ping covers the last hour, session lengths the time since startedAtMs; null without a measurement"`
	Health  Health            `json:"health" desc:"-"`
	Mix     map[string]uint64 `json:"mix" desc:"accepted events by type; unknown types count as other"`
	Process Process           `json:"process" desc:"-"`
}

type RelayFacts struct {
	Version               string `json:"version" desc:"relay release, numbered apart from the plugin's versions"`
	Commit                string `json:"commit" desc:"-"`
	BuiltAt               string `json:"builtAt" desc:"commit time of the revision, not the time of the build"`
	GoVersion             string `json:"goVersion" desc:"-"`
	ProtocolVersion       int    `json:"protocolVersion" desc:"plugins that announce another version are refused"`
	ContractSha256        string `json:"contractSha256" desc:"digest of the generated wire contract"`
	StartedAtMs           int64  `json:"startedAtMs" desc:"kept across a handover to a new release"`
	ServerTimeMs          int64  `json:"serverTimeMs" desc:"time of this snapshot"`
	SigningKey            string `json:"signingKey" desc:"Ed25519 public key that verifies grants, base64url"`
	SigningKeyFingerprint string `json:"signingKeyFingerprint" desc:"first 16 bytes of the key's SHA-256, hex"`
	GrantLifetimeSeconds  int64  `json:"grantLifetimeSeconds" desc:"counted from the in-game approval"`
	Limits                Limits `json:"limits" desc:"connection, message, authentication and rate limits"`
}

type Limits struct {
	IdentityFreshnessSeconds  int64   `json:"identityFreshnessSeconds" desc:"telemetry is refused once the last identity is older"`
	UnauthedBurst             float64 `json:"unauthedBurst" desc:"token-bucket capacity before identification; a message costs one token, and each event in it one more"`
	UnauthedRefillPerSecond   float64 `json:"unauthedRefillPerSecond" desc:"-"`
	AuthedBurst               float64 `json:"authedBurst" desc:"token-bucket capacity after identification; a batch with more events is refused"`
	AuthedRefillPerSecond     float64 `json:"authedRefillPerSecond" desc:"-"`
	SocketsPerAccount         int     `json:"socketsPerAccount" desc:"-"`
	PluginFrameBytesMax       int64   `json:"pluginFrameBytesMax" desc:"-"`
	StreamFrameBytesMax       int64   `json:"streamFrameBytesMax" desc:"applies to frames a consumer sends, not to events it receives"`
	StreamBufferEvents        int     `json:"streamBufferEvents" desc:"unsent events held per stream; further ones are dropped"`
	IdentityTimeoutSeconds    int64   `json:"identityTimeoutSeconds" desc:"a plugin connection without an identity is then closed"`
	PluginPingIntervalSeconds int64   `json:"pluginPingIntervalSeconds" desc:"-"`
	PluginPongTimeoutSeconds  int64   `json:"pluginPongTimeoutSeconds" desc:"counted from an unanswered ping; the connection is then closed"`
	StreamAuthTimeoutSeconds  int64   `json:"streamAuthTimeoutSeconds" desc:"covers the grant and the signed challenge"`
	StreamPingIntervalSeconds int64   `json:"streamPingIntervalSeconds" desc:"-"`
	StreamPongTimeoutSeconds  int64   `json:"streamPongTimeoutSeconds" desc:"counted from an unanswered ping; the stream is then closed"`
	ConsentWaitSeconds        int64   `json:"consentWaitSeconds" desc:"an unanswered in-game prompt then expires"`
	UpgradeBurst              float64 `json:"upgradeBurst" desc:"token-bucket capacity for connection attempts per address; it does not limit open connections"`
	UpgradeRefillPerSecond    float64 `json:"upgradeRefillPerSecond" desc:"-"`
	ConsentBurst              float64 `json:"consentBurst" desc:"token-bucket capacity for prompts to one clan or player, across all services"`
	ConsentRefillPerSecond    float64 `json:"consentRefillPerSecond" desc:"-"`
	PromptBurst               float64 `json:"promptBurst" desc:"token-bucket capacity for claim and verification prompts from one address to one clan or player"`
	PromptRefillPerSecond     float64 `json:"promptRefillPerSecond" desc:"-"`
	DataRequestSecondsMax     int64   `json:"dataRequestSecondsMax" desc:"applies to the wait for a snapshot and to the length of a window"`
	DataRequestBytesMax       int64   `json:"dataRequestBytesMax" desc:"event data collected for one request"`
}

type LiveFigures struct {
	PluginsOnline        int     `json:"pluginsOnline" desc:"includes connections that have not identified a player"`
	PluginsAuthenticated int     `json:"pluginsAuthenticated" desc:"connections that identified a player; two clients on one account count twice"`
	StreamsOpen          int     `json:"streamsOpen" desc:"authenticated connections; a consumer opens one for each clan or player"`
	ConsumersOnline      int     `json:"consumersOnline" desc:"distinct consumer keys, regardless of their number of streams"`
	ClansLive            int     `json:"clansLive" desc:"clans with at least one identified plugin"`
	ClansStreamed        int     `json:"clansStreamed" desc:"clans with at least one open stream"`
	PlayersStreamed      int     `json:"playersStreamed" desc:"players with a personal stream; streams of their clans are not included"`
	RevocationsHeld      int     `json:"revocationsHeld" desc:"a revoked grant is held until its expiry"`
	EventsInPerSecond    float64 `json:"eventsInPerSecond" desc:"accepted events, 10 s average"`
	EventsOutPerSecond   float64 `json:"eventsOutPerSecond" desc:"delivered events, 10 s average"`
	BytesInPerSecond     float64 `json:"bytesInPerSecond" desc:"10 s average"`
	BytesOutPerSecond    float64 `json:"bytesOutPerSecond" desc:"10 s average"`
}

type Totals struct {
	PluginConnections     uint64            `json:"pluginConnections" desc:"every reconnect counts"`
	PluginAuthentications uint64            `json:"pluginAuthentications" desc:"connections that identified a player, each counted once"`
	StreamConnections     uint64            `json:"streamConnections" desc:"every reconnect counts"`
	StreamAuthentications uint64            `json:"streamAuthentications" desc:"connections with a valid grant and proof of its private key"`
	EventsAccepted        uint64            `json:"eventsAccepted" desc:"includes events without a connected consumer"`
	EventsDelivered       uint64            `json:"eventsDelivered" desc:"counted once per receiving stream"`
	BytesIn               uint64            `json:"bytesIn" desc:"plugin and consumer messages, without protocol overhead"`
	BytesOut              uint64            `json:"bytesOut" desc:"plugin and consumer messages, without protocol overhead"`
	Claims                map[string]uint64 `json:"claims" desc:"clan authorization requests by outcome"`
	PlayerClaims          map[string]uint64 `json:"playerClaims" desc:"player authorization requests by outcome"`
	Verifies              map[string]uint64 `json:"verifies" desc:"requests to confirm a player's name and account, by outcome"`
	DataRequests          map[string]uint64 `json:"dataRequests" desc:"snapshots and time-limited windows requested by authorized services, by outcome"`
	CommandRequests       map[string]uint64 `json:"commandRequests" desc:"command submissions by outcome, including rejected ones"`
	Commands              map[string]uint64 `json:"commands" desc:"commands accepted for delivery, by type"`
	CommandFramesSent     uint64            `json:"commandFramesSent" desc:"counted once per receiving plugin connection"`
	Revokes               map[string]uint64 `json:"revokes" desc:"consumer-initiated grant revocations by outcome"`
	StreamsRevoked        uint64            `json:"streamsRevoked" desc:"streams closed by consumer-initiated revocations"`
}

type Latency struct {
	PluginPingP50Ms        *float64 `json:"pluginPingP50Ms" desc:"half of the answers in the last hour took at most this long"`
	PluginPingP95Ms        *float64 `json:"pluginPingP95Ms" desc:"95% of the answers in the last hour took at most this long"`
	PluginPingP99Ms        *float64 `json:"pluginPingP99Ms" desc:"99% of the answers in the last hour took at most this long"`
	StreamPingP50Ms        *float64 `json:"streamPingP50Ms" desc:"half of the answers in the last hour took at most this long"`
	StreamPingP95Ms        *float64 `json:"streamPingP95Ms" desc:"95% of the answers in the last hour took at most this long"`
	StreamPingP99Ms        *float64 `json:"streamPingP99Ms" desc:"99% of the answers in the last hour took at most this long"`
	PluginSessionP50Second *float64 `json:"pluginSessionP50Seconds" desc:"closed connections only"`
	StreamSessionP50Second *float64 `json:"streamSessionP50Seconds" desc:"closed streams only"`
}

type Health struct {
	Refusals           map[string]uint64 `json:"refusals" desc:"refused telemetry by reason; a batch counts once"`
	PluginDisconnects  map[string]uint64 `json:"pluginDisconnects" desc:"by cause"`
	StreamDisconnects  map[string]uint64 `json:"streamDisconnects" desc:"by cause"`
	StreamAuthFailures map[string]uint64 `json:"streamAuthFailures" desc:"by reason"`
	Duplicates         uint64            `json:"duplicates" desc:"repeated batches and unchanged snapshots"`
	Throttled          uint64            `json:"throttled" desc:"includes batches above the size limit; a batch counts once"`
	SlowConsumerDrops  uint64            `json:"slowConsumerDrops" desc:"events discarded because a stream's buffer was full"`
	ProtocolRefusals   uint64            `json:"protocolRefusals" desc:"-"`
	IdentityTimeouts   uint64            `json:"identityTimeouts" desc:"plugin 1.0.0 causes these at the login screen and without a clan"`
	DedupRatio         *float64          `json:"dedupRatio" desc:"duplicates / (accepted + duplicates)"`
	DeliveryRatio      *float64          `json:"deliveryRatio" desc:"delivered / (delivered + slow-consumer drops)"`
	FanOutRatio        *float64          `json:"fanOutRatio" desc:"delivered / accepted; events without a connected consumer lower it"`
}

type Process struct {
	MemoryBytes uint64  `json:"memoryBytes" desc:"obtained by the Go runtime, including free pages"`
	HeapBytes   uint64  `json:"heapBytes" desc:"includes garbage not yet collected"`
	Goroutines  int     `json:"goroutines" desc:"-"`
	GCCycles    uint32  `json:"gcCycles" desc:"-"`
	GCPauseMs   float64 `json:"gcPauseMs" desc:"-"`
	OpenFiles   int     `json:"openFiles" desc:"includes network connections"`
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
