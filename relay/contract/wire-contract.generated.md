# ClanSocket relay — wire contract

Generated from the Go wire types by `cmd/contractgen`. Do not edit; change the source and run `go run ./cmd/contractgen`.

## endpoints

| method | path | auth | request | response |
| --- | --- | --- | --- | --- |
| WS | `/data` | game identity (accountHash, clanName, clanRank) | Envelope batches upstream | welcome, identity_ok, and relay-to-plugin commands |
| WS | `GET /v1/clans/{clanId}/stream` | grant + possession proof | auth, proof, subscribe, unsubscribe, pong | challenge, auth_ok, auth_fail, event, ping |
| POST | `POST /v1/clans/{clanId}/commands` | grant + request signature | {type, payload} | {data:{delivered}} |
| POST | `POST /v1/clans/{clanId}/claim` | in-game owner or deputy consent | {consumerKey, requestingName, requestedRsn} | {data:{grant}} · 409 · 429 · 504 |
| POST | `POST /v1/clans/{clanId}/verify` | in-game rsn holder consent | {requestedRsn, requestingName} | {data:{rsn, accountHash}} · 409 · 429 · 504 |
| GET | `/metrics` | none | — | socket, subscriber and batch counters |

## frame vocabulary

### plugin → relay

control and response frames the relay reads; every other event type is opaque telemetry it fans on

- `identity`
- `login_state`
- `claim_consent_response`
- `rsn_verify_response`

### relay → plugin

session frames plus the consumer command set below

- `welcome`
- `identity_ok`
- `reidentify`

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

The frozen plugin's closed command set; a consumer sends one on `POST /v1/clans/{clanId}/commands`.

| command | payload fields |
| --- | --- |
| `broadcast` | `message` |
| `clan_reminder` | `reason`, `clanName` |
| `clan_config_request` | opaque |
| `clan_config_push` | opaque |
| `rsn_verify_request` | `requestId`, `requestingDisplayName`, `requestedRsn`, `expiresAt` |
| `rsn_verify_cancelled` | `requestId` |
| `claim_consent_request` | `requestId`, `requestingDisplayName`, `requestedRsn`, `requestedClanName`, `expiresAt` |
| `claim_consent_cancelled` | `requestId` |

## structures

### Envelope

the plugin's batch frame on `/data`

| field | json | type |
| --- | --- | --- |
| Seq | `seq` | `int64` |
| Tick | `tick` | `int64` |
| Events | `events` | `[]types.Event` |

### Event

one item inside a batch; `type` selects the shape, the rest is telemetry

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |
| DedupHash | `dedupHash` | `string` |

### Identity

the identity event the game proves; folds into the tenant key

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

a relay-to-plugin command; `payload` carries the command's own fields

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |
| Payload | `payload` | `json.RawMessage` |

## actions and states

- consent actions: `confirm`, `reject`
- login states: `LOGGED_IN`, `LOGIN_SCREEN`
- command headers: `X-ClanSocket-Grant`, `X-ClanSocket-Timestamp`, `X-ClanSocket-Signature`
