# ClanSocket relay

## Purpose

`runtime/server/entrypoints/` holds the relay server's binary. It loads the relay signing key from an env seed and builds the counters, the session registry and the consumer registry. It mounts the plugin socket listener on `/data`, the consumer listener on `GET /v1/clans/{clanId}/stream` and the instruction endpoint on `POST /v1/clans/{clanId}/commands`. It serves the insight page at `/` from `presentation/assets/`, the relay-wide `/v1/stats` snapshot, its `/v1/stats/stream` feed and the `/v1/status.svg` badge. With `CLANSOCKET_WATCHDOG_URL` set it passes `/v1/history` and `/v1/incidents` through to the watchdog.

The relay is one root of the ClanSocket taxonomy, and its containers sit directly in this folder. `core/` holds types, constants, rules, policies and other pure logic. `runtime/` holds every file with an effect: listeners, endpoints, state, registries, coordinators, counters, readers and the binaries. `presentation/` holds the page's assets, views and chart widget, and the writers of the badge and the protocol reference. Each folder below a container is one Go package, and each binary takes the folder `runtime/<subject>/entrypoints/`. The six binaries are `server`, `protocol` for the wire contract and the API reference, `wire` for the plugin's wire surface, `icon` for the page's icon and badge, `traffic` for a synthetic plugin, and `consumer` for a trial service. `documents/shapes/taxonomy.shape.md` gives each word its reason.

The plugin-facing files are the socket listener, the request predicate a batch must pass, tenancy folded from the identity frame's clan name, the bucket and account throttling, the capture cache, the batch counter and the session state. The consumer-facing files are the endpoints of each edge, the consumer listener and registry, the figure counters and their emitter, reporter and view. The grant and rank policies, the claim and verification coordinators and the revocation state serve both.

`runtime/listeners/socket_listener.go` holds the plugin connection: a per-IP upgrade limit, a 30 second identity timeout, a ping heartbeat, and the reader and writer loops. `runtime/listeners/batch_listener.go` handles the frozen plugin's own frames. `hello` is answered with a flat `welcome` carrying the session id. A `batch` is read with its sequence checked, identity first, and each event is charged against the session's token bucket. The identity event folds the in-game clan name into the tenant key with `rules.FoldClan`, keeps the account that `rules.PlayerKey` turns into a player's key, marks the session authenticated, and is answered with `identity_ok`.

`runtime/registries/consumer_registry.go` holds the consumer table indexed by the key of a clan or a player. It routes each tagged payload to the subscriptions under that key whose runtime filter admits its event type. A player's subscription also needs its grant among the ones the player's plugin named. A full channel drops the payload in place of queuing it. One slow consumer blocks no other, and no payload is persisted.

The relay keeps no accounts, consumer keys or grants. It holds the digests of revoked grants in memory, each until its grant expires. `core/policies/grant_policy.go` is the grant authority. It signs a canonical grant (folded clan name or player key, the consumer's ed25519 public key, issued and expiry) with the relay key, verifies one, and checks a consumer's possession proof.

- The subscribe edge, `runtime/listeners/consumer_listener.go`, reads a first `{type:auth,grant}` frame and verifies that the grant is genuine and for the path clan. It issues a nonce and admits the connection when the consumer signs that nonce with the key its grant binds. A bad grant or proof gets `{type:auth_fail,reason}`, and a silent client closes with 4001. `auth_ok` registers one subscription that pushes `{type:event}` frames and narrows on a runtime `{type:subscribe}`.
- The instruction edge, `runtime/endpoints/instruction_endpoint.go` on `POST /v1/clans/{clanId}/commands`, checks the grant, a fresh timestamp and a consumer signature over the body. It validates the type against the frozen plugin's vocabulary and submits the frame through `Sessions.Deliver` to the clan's plugin sockets.
- Two notary edges open a correlation through their coordinator under `runtime/coordinators/`, fan a request to the clan's plugin sockets and hold the consumer's request open across the window. The claim edge, `claim_endpoint.go` on `POST /v1/clans/{clanId}/claim`, mints a grant when an owner or deputy owner confirms, with the rank checked by `core/policies/rank_policy.go`. The verification edge, `verification_endpoint.go` on `POST /v1/clans/{clanId}/verify`, mints none. When the in-game holder of the requested name confirms, it returns that socket's authenticated identity as the `(rsn, accountHash)` proof. `POST /v1/verify` does the same for a player of any clan or none. Both endpoints sit in `runtime/endpoints/`.
- The revocation edge, `revocation_endpoint.go` on `POST /v1/clans/{clanId}/revoke`, takes a request signed like a command. It refuses the grant from then on and closes its streams.
- The data request edge, `request_endpoint.go` on `POST /v1/clans/{clanId}/data-requests`, asks one member for chosen streams, as a snapshot or over a window of at most 300 seconds. It needs a grant, the request signature, the member's confirmation in the game and plugin `1.1.0`.
- The player edges serve one player with or without a clan. `POST /v1/players/claim` asks a player by name and mints a grant for the account that confirms. `/v1/players/{accountHash}` carries the `stream`, `commands`, `revoke` and `data-requests` of that grant. They need plugin `1.2.0`. `account_listener.go` reads the player's answer and the list of grants the plugin still allows.

The design is fixed by the four positions in `documents/contexts/conduit.context.md`. Traffic runs both ways and both directions are relays. Payloads are never persisted. Delivery is best-effort end to end. The relay page is the one first-party surface and shows relay-wide figures alone.

## When to use

- Anything on the `plugin → clansocket → consumer` path: accepting a socket, gating a batch, folding tenancy, throttling, fanning out.
- Anything on the `consumer → clansocket → plugin` path: relaying a command the frozen plugin already accepts, authorised by a signed grant.
- Verifying a consumer's authority, a signed grant plus a possession proof, without any stored account or key.

## When not to use

- A configuration database: the relay verifies signed grants and keeps no accounts, keys or grants of its own.
- A table for anything payload-shaped: an event log, a retry queue, a projection, a cache.
- A per-member filter: roster and scope belong to the consumer.
- A command the plugin does not implement: that is a plugin release and never a relay addition.

## Install

`go.mod` at this root declares the Go module `relay` and its dependencies. The page is the Rust member `insight`, which `relay-web` builds. Each step runs through its own label.

## Quick start

```sh EXAMPLE: Run the relay's own gate
```

`relay-verify` builds the page through `relay-web`, builds, vets and tests the module, and checks the plugin wire contract. Its tests run under Go's race detector, which needs a C compiler. The steps also run alone: `relay-web`, `relay-build`, `relay-vet`, `relay-test`, `relay-wire`, `relay-wire-check` to compare and write nothing, `relay-contract` and `relay-brand`.

To see events pass on one machine, start the relay in one terminal of this folder, once `relay-web` has built the page. The seed below is new at each start and is never printed. A server keeps one seed, as each grant is signed with it.

```sh EXAMPLE: Start a relay with a seed of its own
seed="$(openssl rand 32 | basenc --base64url -w0)"
CLANSOCKET_ADDR=127.0.0.1:8787 CLANSOCKET_SIGNING_SEED="${seed%=}" go run ./runtime/server/entrypoints
```

A synthetic plugin then connects from a second terminal and sends events for a minute. `-h` lists its options, such as the clan, the name and the length of the run. With `-approve` it says yes to a service that asks for the player's own data. The page at `http://127.0.0.1:8787` shows its figures.

```sh EXAMPLE: Send events from a synthetic plugin
go run ./runtime/traffic/entrypoints
```

A trial service asks one player for that player's own data and prints each event it receives. The player has to be in the game with plugin 1.2.0 on the same relay, or be the synthetic plugin with `-approve`. It holds its key and its grant in memory alone.

```sh EXAMPLE: Ask a player and print the events
go run ./runtime/consumer/entrypoints -rsn "a player"
```

## Configuration

`runtime/server/entrypoints/server_entrypoint.go` reads the listen address from `CLANSOCKET_ADDR` and the relay signing key from `CLANSOCKET_SIGNING_SEED`, a base64url ed25519 seed. A bad or missing seed fails the boot. With `CLANSOCKET_BEHIND_PROXY=1` the per-address limits read the caller from `X-Forwarded-For`, and the deployed unit sets it. The ingest listener carries its freshness, throttle, timeout and read-limit values, and the subscribe listener its buffer, auth timeout and heartbeat intervals, both constructed in that file. The other limits sit in `core/constants/server_constants.go`. The relay keeps no configuration store: a consumer's authority travels in its signed grant.

## Dependencies

The relay depends on no other member at run time.

## AI context

- Payloads touch no disk. A payload exists in memory for as long as it takes to forward. A consumer that is not connected, or one behind on its channel, misses what arrived while it was gone, and that loss is counted and never queued.
- Upstream, identity is what the plugin reports from the game client: `batch_listener.go` reads `accountHash`, `clanName` and `clanRank` off the identity frame and folds the clan name into the tenant key. The relay has no second proof of it. Downstream, a signed grant proves the consumer.
- The subscribe handshake runs `{type:auth,grant}`, then `{type:challenge,nonce}`, then `{type:proof,signature}`. Runtime `{type:subscribe}` and `{type:unsubscribe}` narrow the live filter. A WebSocket ping heartbeat drops a dead connection with a 1011 close.
- HTTP carries no interactive nonce. On the command edge the request signature with the timestamp skew window is the possession proof.
- Each notary request carries a numeric id, and the edge answers 409 when no plugin socket of the clan is online. `batch_listener.go` routes the upstream `claim_consent_response` and `rsn_verify_response` to their coordinators. The claim coordinator checks the responder's live rank and the clan match. The verification coordinator matches the responder's clan and its authenticated name, folded through `rules.FoldRSN`. A `confirm` resolves, and a `reject` or a timeout does not.
- A Go file is named `<subject>_<concern>.go` in the snake dialect of the base taxonomy and sits in the concern folder of the container its effects place it in. The project gate's placement check judges it.
- The frozen plugin closes the command vocabulary. `SocketConstants.java` and the dispatch of `SocketListener.java` in the plugin hold it.

## Domains

- **networking**: transport, websockets
- **security**: authentication, rate-limiting

## Disposal

- The relay is the provider product, and removing it removes the provider. Its shape is retired only by a change of the product's vision.
- The shell `package.json` leaves with the module.
