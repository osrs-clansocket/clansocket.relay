# ClanSocket relay wire contract

Generated from the Go wire types and `contract/plugin-wire.generated.json` by `cmd/contractgen`. Do not edit; change the source and run `go run ./cmd/contractgen`.

## endpoints

| method | path | auth | request | response |
| --- | --- | --- | --- | --- |
| WS | `/data` | game identity (accountHash, clanName, clanRank) | hello, batch, claim_consent_response, rsn_verify_response, clan_config_request | welcome, identity_ok, reidentify, error, and relay-to-plugin commands |
| WS | `GET /v1/clans/{clanId}/stream` | grant + possession proof, refused once revoked | auth, proof, subscribe, unsubscribe, pong | challenge, auth_ok, auth_fail, event {event, id, accountHash, data}, ping; closed on revoke |
| POST | `POST /v1/clans/{clanId}/commands` | grant + request signature | {type, payload, accountHash?}; accountHash addresses one member's sockets | {data:{delivered}} |
| POST | `POST /v1/clans/{clanId}/revoke` | grant + request signature | {} | {data:{revoked, closed}}; the grant is refused until its expiry, held in memory |
| POST | `POST /v1/clans/{clanId}/claim` | in-game owner or deputy consent | {consumerKey, requestingName, requestedRsn} | {data:{grant, confirmedBy:{rsn, clanRank}, clanProof}} · 409 · 429 · 504 |
| POST | `POST /v1/clans/{clanId}/verify` | in-game rsn holder consent | {requestedRsn, requestingName} | {data:{rsn, accountHash}} · 409 · 429 · 504 |
| POST | `POST /v1/verify` | in-game rsn holder consent, any clan or none | {requestedRsn, requestingName} | {data:{rsn, accountHash}} · 409 · 429 · 504 |
| GET | `GET /v1/stats` | none, rate-limited per address | none | the relay-wide `Stats` snapshot as JSON; no clan, member or payload data |
| SSE | `GET /v1/stats/stream` | none, rate-limited per address, capped readers (503) | none | `event: stats` frames carrying the `Stats` snapshot, sent on change and at most once per second |
| GET | `GET /v1/history?range=24h|7d|30d|90d` | none, rate-limited per address | none | uptime share, peaks, at most 288 merged samples and one row per day for the range, from the watchdog beside the relay |
| GET | `GET /v1/incidents` | none, rate-limited per address | none | every unreachable, slow and restart incident of the last 90 days, newest first, from the watchdog |
| GET | `GET /v1/status.svg` | none, rate-limited per address | none | an SVG badge with the relay state, the plugins online and the 24-hour uptime from the watchdog |
| GET | `GET /` | none | none | the relay insight page; its assets under `/assets/`, self-hosted, under a self-only content security policy |
| GET | `GET /.well-known/security.txt` | none | none | the security contact |

## plugin → relay

The frozen plugin's frames, read from `github:osrs-clansocket/clansocket-plugin@main`, protocol version 1. Every frame is flat: its fields sit beside `type`.

| frame | fields |
| --- | --- |
| `batch` | `events`, `seq`, `tick` |
| `claim_consent_response` | `action`, `clanProof`, `requestId` |
| `clan_config_request` | none |
| `hello` | `protocolVersion`, `token` |
| `rsn_verify_response` | `action`, `clanProof`, `requestId` |

### batch events

Every event the plugin batches. The relay reads `identity` and `login_state`, and fans every event to the clan's consumers as `{type:event, event, id, accountHash, data}`, with the event object as `data`.

| event | fields |
| --- | --- |
| `bank_close` | `bankValue`, `changes`, `durationMs`, `hash`, `items`, `netValue`, `where` |
| `bank_open` | `hash`, `items` |
| `boosts` | `boosts`, `hash` |
| `chat` | `channel`, `eventTs`, `kind`, `senderRsn`, `text`, `world` |
| `clan_roster` | `clanName`, `fingerprint`, `members` |
| `clan_titles_snapshot` | `clanName`, `fingerprint`, `titles` |
| `clue_completed` | `cluesCompletedBefore`, `tier`, `total`, `where` |
| `clue_opened` | `itemId`, `itemName`, `tier`, `where` |
| `collection_log_entry` | `category`, `itemId`, `itemName`, `sourceKind`, `where` |
| `collection_log_snapshot` | `hash`, `itemCount`, `items` |
| `combat_achievement_completed` | `bossId`, `bossName`, `name`, `points`, `pointsBefore`, `taskId`, `taskType`, `tier` |
| `combat_achievements_catalog` | `hash`, `tasks` |
| `combat_achievements_snapshot` | `completedTasks`, `hash`, `tierCounts`, `totalCompleted` |
| `container` | `containerLabel`, `hash`, `items` |
| `container_delta` | `cause`, `changes`, `containerLabel` |
| `damage_dealt` | `amount`, `attackStyle`, `hitsplatName`, `hitsplatType`, `targetId`, `targetKind`, `targetName` |
| `damage_taken` | `amount`, `hitsplatName`, `hitsplatType`, `sourceId`, `sourceKind`, `sourceName` |
| `death` | `area`, `causeCategory`, `causeCombatLevel`, `causeId`, `causeKind`, `causeName`, `hpBefore`, `plane`, `regionId`, `regionName`, `respawnArea`, `respawnPlane`, `respawnRegionId`, `respawnRegionName`, `respawnX`, `respawnY`, `world`, `x`, `y` |
| `diaries` | `diaries`, `hash` |
| `diary_completed` | `diariesCompletedBefore`, `region`, `tier`, `where` |
| `farming_patch` | `value`, `varbitId`, `where` |
| `identity` | `accountHash`, `accountType`, `activity`, `clanJoinedAt`, `clanMemberCount`, `clanName`, `clanOnlineCount`, `clanRank`, `pluginVersion`, `rsn`, `schemaVersion`, `sessionStart`, `world`, `worldTypes` |
| `interacting` | `targetId`, `targetKind`, `targetName` |
| `level_up` | `level`, `levelBefore`, `skill`, `where`, `xpBefore`, `xpGained` |
| `location` | `area`, `plane`, `region`, `regionName`, `x`, `y` |
| `login_state` | `state` |
| `loot` | `items`, `kc`, `source`, `sourceId`, `sourceLevel`, `sourceType`, `where` |
| `menu_action` | `action`, `id`, `option`, `target`, `targetKind` |
| `pet_drop` | `message`, `petItemId`, `petName`, `sourceId`, `sourceKind`, `sourceName`, `trigger`, `where` |
| `prayers` | `active`, `hash` |
| `quest_completed` | `id`, `name`, `questsCompletedBefore`, `where` |
| `quests` | `hash`, `quests` |
| `rune_pouch` | `hash`, `slots` |
| `slayer` | `area`, `areaName`, `bossId`, `bossName`, `count`, `countOriginal`, `hash`, `master`, `masterName`, `points`, `target`, `targetName`, `tasksCompleted`, `wildyTasksCompleted` |
| `stats` | `hash`, `skills` |
| `status_effect` | `active`, `effect`, `where` |
| `vitals` | `energy`, `hitpoints`, `maxHitpoints`, `maxPrayer`, `prayer`, `spec`, `weight` |
| `world_hop` | `fromWorld`, `toWorld` |
| `xp_gained` | `delta`, `skill`, `xp` |

## relay → plugin

Every frame the relay writes to a plugin socket, flat, with the fields the plugin reads.

| frame | fields |
| --- | --- |
| `welcome` | `sessionId` |
| `identity_ok` | none |
| `reidentify` | none |
| `error` | `reason` |
| `broadcast` | `message` |
| `clan_reminder` | `clanName`, `reason` |
| `clan_config_push` | `payload` |
| `rsn_verify_request` | `expiresAt`, `requestId`, `requestedRsn`, `requestingDisplayName` |
| `rsn_verify_cancelled` | `requestId` |
| `claim_consent_request` | `expiresAt`, `requestId`, `requestedClanName`, `requestedRsn`, `requestingDisplayName` |
| `claim_consent_cancelled` | `requestId` |

## frame vocabulary

### relay ↔ consumer (stream)

the subscribe websocket handshake and its live frames

- `auth`
- `challenge`
- `proof`
- `auth_ok`
- `auth_fail`
- `event`
- `subscribe`
- `unsubscribe`
- `ping`
- `pong`

## consumer commands

What a consumer sends on `POST /v1/clans/{clanId}/commands` as `{type, payload}`. The relay copies the listed `payload` fields flat into the plugin frame and drops every other field.

| command | payload fields |
| --- | --- |
| `broadcast` | `message` |
| `clan_config_push` | the consumer's `payload` object, carried as the frame's `payload` |
| `clan_reminder` | `reason`, `clanName` |

## structures

### Envelope

the body of the plugin's `batch` frame on `/data`

| field | json | type |
| --- | --- | --- |
| Seq | `seq` | `int64` |
| Tick | `tick` | `int64` |
| Events | `events` | `[]types.Event` |

### Event

one item inside a batch; `type` selects the shape, `hash` marks a snapshot the relay deduplicates per type and container

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |
| Hash | `hash` | `string` |
| ContainerLabel | `containerLabel` | `string` |

### Identity

what the relay reads from the identity event; the clan name folds into the tenant key

| field | json | type |
| --- | --- | --- |
| AccountHash | `accountHash` | `string` |
| RSN | `rsn` | `string` |
| ClanName | `clanName` | `string` |
| ClanRank | `clanRank` | `string` |
| LoggedIn | `loggedIn` | `bool` |
| ObservedAt | `observedAt` | `int64` |

### Tagged

a payload the relay fans to consumers, tagged with its resolved clan

| field | json | type |
| --- | --- | --- |
| ClanID | `clanId` | `string` |
| AccountHash | `accountHash` | `string` |
| EventType | `eventType` | `string` |
| ReceivedAt | `receivedAt` | `int64` |
| Body | `body` | `json.RawMessage` |

### Frame

a relay-to-plugin frame; its fields sit flat beside `type`

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |

## stats

The body of `GET /v1/stats` and of each `event: stats` frame on `GET /v1/stats/stream`, schema 1. Fields are only ever added; a consumer ignores a field it does not know. Every figure is relay-wide and carries no clan, member, account or payload data.

| field | type | meaning |
| --- | --- | --- |
| `schema` | `int` | payload schema version; fields are only ever added |
| `relay` | `object` | what this relay is and how it is configured |
| `relay.version` | `string` | release version |
| `relay.commit` | `string` | source revision |
| `relay.builtAt` | `string` | source revision time |
| `relay.goVersion` | `string` | Go toolchain |
| `relay.protocolVersion` | `int` | plugin protocol version |
| `relay.contractSha256` | `string` | sha256 of the generated wire contract |
| `relay.startedAtMs` | `int64` | process start, unix ms |
| `relay.serverTimeMs` | `int64` | time of this snapshot, unix ms |
| `relay.signingKey` | `string` | grant signing public key, base64url ed25519 |
| `relay.signingKeyFingerprint` | `string` | sha256 of the signing public key, hex |
| `relay.grantLifetimeSeconds` | `int64` | lifetime of a claimed grant |
| `relay.limits` | `object` | operating limits |
| `relay.limits.identityFreshnessSeconds` | `int64` | age after which a plugin must identify again |
| `relay.limits.unauthedBurst` | `float64` | frames an unidentified socket may send at once |
| `relay.limits.unauthedRefillPerSecond` | `float64` | frame refill rate before identity |
| `relay.limits.authedBurst` | `float64` | frames an identified socket may send at once |
| `relay.limits.authedRefillPerSecond` | `float64` | frame refill rate after identity |
| `relay.limits.socketsPerAccount` | `int` | plugin sockets one account may hold |
| `relay.limits.pluginFrameBytesMax` | `int64` | largest plugin frame |
| `relay.limits.streamFrameBytesMax` | `int64` | largest consumer stream frame |
| `relay.limits.streamBufferEvents` | `int` | events held for a slow stream before drops |
| `relay.limits.identityTimeoutSeconds` | `int64` | time a plugin has to identify |
| `relay.limits.pluginPingIntervalSeconds` | `int64` | plugin ping interval |
| `relay.limits.pluginPongTimeoutSeconds` | `int64` | plugin pong deadline |
| `relay.limits.streamAuthTimeoutSeconds` | `int64` | time a stream has to prove its grant |
| `relay.limits.streamPingIntervalSeconds` | `int64` | stream ping interval |
| `relay.limits.streamPongTimeoutSeconds` | `int64` | stream pong deadline |
| `relay.limits.consentWaitSeconds` | `int64` | time a claim or verify prompt waits for the player |
| `relay.limits.upgradeBurst` | `float64` | plugin connections one address may open at once |
| `relay.limits.upgradeRefillPerSecond` | `float64` | plugin connection refill rate per address |
| `relay.limits.consentBurst` | `float64` | claim or verify prompts one clan may receive at once |
| `relay.limits.consentRefillPerSecond` | `float64` | prompt refill rate per clan |
| `live` | `object` | the relay at this moment |
| `live.pluginsOnline` | `int` | open plugin sockets |
| `live.pluginsAuthenticated` | `int` | plugin sockets with a verified game identity |
| `live.streamsOpen` | `int` | open consumer streams |
| `live.consumersOnline` | `int` | distinct consumer keys holding a stream |
| `live.clansLive` | `int` | clans with at least one identified plugin, as a count |
| `live.clansStreamed` | `int` | clans with at least one open stream, as a count |
| `live.revocationsHeld` | `int` | revoked grants held until their expiry |
| `live.eventsInPerSecond` | `float64` | events accepted per second, 10 s window |
| `live.eventsOutPerSecond` | `float64` | events delivered per second, 10 s window |
| `live.bytesInPerSecond` | `float64` | bytes received per second, 10 s window |
| `live.bytesOutPerSecond` | `float64` | bytes sent per second, 10 s window |
| `totals` | `object` | counts since the relay started |
| `totals.pluginConnections` | `uint64` | plugin sockets opened |
| `totals.pluginAuthentications` | `uint64` | plugin sockets that identified |
| `totals.streamConnections` | `uint64` | consumer streams opened |
| `totals.streamAuthentications` | `uint64` | consumer streams that proved their grant |
| `totals.eventsAccepted` | `uint64` | plugin events accepted |
| `totals.eventsDelivered` | `uint64` | event frames written to consumer streams |
| `totals.bytesIn` | `uint64` | bytes received from plugins and consumers |
| `totals.bytesOut` | `uint64` | bytes sent to plugins and consumers |
| `totals.claims` | `map[string]uint64` | clan claims by outcome |
| `totals.verifies` | `map[string]uint64` | name verifications by outcome |
| `totals.commandRequests` | `map[string]uint64` | command requests by outcome |
| `totals.commands` | `map[string]uint64` | accepted commands by type |
| `totals.commandFramesSent` | `uint64` | command frames written to plugin sockets |
| `totals.revokes` | `map[string]uint64` | revoke requests by outcome |
| `totals.streamsRevoked` | `uint64` | streams closed by a revoke |
| `latency` | `object` | round trips and session lengths |
| `latency.pluginPingP50Ms` | `float64 or null` | plugin ping round trip, median bucket bound; null before the first ping |
| `latency.pluginPingP95Ms` | `float64 or null` | plugin ping round trip, 95th percentile bucket bound; null before the first ping |
| `latency.pluginPingP99Ms` | `float64 or null` | plugin ping round trip, 99th percentile bucket bound; null before the first ping |
| `latency.streamPingP50Ms` | `float64 or null` | stream ping round trip, median bucket bound; null before the first pong |
| `latency.streamPingP95Ms` | `float64 or null` | stream ping round trip, 95th percentile bucket bound; null before the first pong |
| `latency.streamPingP99Ms` | `float64 or null` | stream ping round trip, 99th percentile bucket bound; null before the first pong |
| `latency.pluginSessionP50Seconds` | `float64 or null` | closed plugin session length, median bucket bound; null before the first close |
| `latency.streamSessionP50Seconds` | `float64 or null` | closed stream length, median bucket bound; null before the first close |
| `health` | `object` | refusals, drops and disconnects |
| `health.refusals` | `map[string]uint64` | plugin telemetry refused, by reason |
| `health.pluginDisconnects` | `map[string]uint64` | plugin sockets closed, by cause |
| `health.streamDisconnects` | `map[string]uint64` | consumer streams closed, by cause |
| `health.streamAuthFailures` | `map[string]uint64` | stream handshakes refused, by reason |
| `health.duplicates` | `uint64` | replayed batches and repeated snapshots dropped |
| `health.throttled` | `uint64` | frames refused by a rate limit |
| `health.slowConsumerDrops` | `uint64` | events dropped for a full stream buffer |
| `health.protocolRefusals` | `uint64` | plugins refused for another protocol version |
| `health.identityTimeouts` | `uint64` | plugins closed for not identifying in time |
| `health.dedupRatio` | `float64 or null` | duplicates over accepted plus duplicates; null before the first event |
| `health.deliveryRatio` | `float64 or null` | delivered over delivered plus dropped; null before the first delivery |
| `health.fanOutRatio` | `float64 or null` | events delivered per event accepted; null before the first event |
| `mix` | `map[string]uint64` | accepted events per plugin event type, relay-wide; unknown types count as other |
| `process` | `object` | the relay process |
| `process.memoryBytes` | `uint64` | memory obtained from the system |
| `process.heapBytes` | `uint64` | live heap |
| `process.goroutines` | `int` | running goroutines |
| `process.gcCycles` | `uint32` | completed garbage collections |
| `process.gcPauseMs` | `float64` | last garbage collection pause |
| `process.openFiles` | `int` | open file descriptors |

## actions and states

- consent actions: `confirm`, `reject`
- login states: `LOGGED_IN`, `LOGIN_SCREEN`
- command headers: `X-ClanSocket-Grant`, `X-ClanSocket-Timestamp`, `X-ClanSocket-Signature`
