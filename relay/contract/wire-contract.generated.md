# ClanSocket relay — wire contract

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
| GET | `/metrics` | none | — | socket, subscriber, batch and revocation counters |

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

## actions and states

- consent actions: `confirm`, `reject`
- login states: `LOGGED_IN`, `LOGIN_SCREEN`
- command headers: `X-ClanSocket-Grant`, `X-ClanSocket-Timestamp`, `X-ClanSocket-Signature`
