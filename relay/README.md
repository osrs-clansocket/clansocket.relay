<!-- govlab.docs: generated from _manifest.json — edit the manifest, run "npm run docs:generate"; do not edit this generated file. -->

# @clansocket/go-app

<!-- concern:overview -->

## Purpose

`cmd/clansocket/` is the one binary: it loads the relay signing key from an env seed, builds the batch counters, the plugin session store and the subscriber registry, mounts the plugin socket listener on `/data`, the consumer subscribe listener on `GET /v1/clans/{clanId}/stream` and the command endpoint on `POST /v1/clans/{clanId}/commands`. It serves the relay page at `/` from `web/`, the relay-wide `/v1/stats` snapshot, its `/v1/stats/stream` feed and the `/v1/status.svg` badge. With `CLANSOCKET_WATCHDOG_URL` set it passes `/v1/history` and `/v1/incidents` through to the watchdog. `internal/ingest/` is the plugin-facing side — the socket accept, the telemetry guard a batch must pass, tenancy folded from the identity frame's clan name, per-socket throttling, the dedup cache, the batch counters and the session store — laid out as concern folders (`caches`, `constants`, `counters`, `factories`, `guards`, `listeners`, `stores`, `throttling`, `types`) under the one governed root the provider's `taxonomy.config.mjs` declares. `internal/ingest/listeners/socket_listener.go` holds the plugin connection: a per-IP upgrade limit, a 30 second identity timeout, a ping heartbeat, and the reader and writer loops. `internal/ingest/listeners/batch_listener.go` handles the frozen plugin's own frames: `hello` is answered with a flat `welcome` carrying the session id, a `batch` is read with its sequence checked, identity first, and each event charged against the session's token bucket. The identity event folds the in-game clan name into the tenant key with `types.FoldClan`, marks the session authenticated, and is answered with `identity_ok`. `internal/delivery/` is the consumer-facing fan-out: `internal/delivery/registries/subscriber_registry.go` holds the subscriber table indexed by clan and routes each tagged payload only to the subscriptions scoped to that clan whose runtime filter admits its event type, dropping on a full channel rather than queuing, so one slow subscriber never blocks another and no payload is persisted. Auth is stateless: the relay keeps no accounts, keys or grants. `internal/identity/policies/grant_policy.go` is the grant authority — it signs a canonical grant (folded clan name, the consumer's ed25519 public key, issued and expiry) with the relay key, verifies one, and checks a consumer's possession proof. On the subscribe edge `internal/delivery/listeners/subscriber_listener.go` reads a first `{type:auth,grant}` frame, verifies the grant is genuine and for the path clan, issues a nonce, and admits the connection only when the consumer signs that nonce with the key its grant binds; a bad grant or proof gets `{type:auth_fail,reason}`, a silent client closes with 4001, and `auth_ok` registers one subscription that pushes `{type:event}` frames and narrows on a runtime `{type:subscribe}`. The command direction verifies the same grant plus a request signature: `internal/delivery/listeners/command_listener.go` on `POST /v1/clans/{clanId}/commands` checks the grant, a fresh timestamp and a consumer signature over the body, validates the type against the frozen plugin's vocabulary, and submits the frame through `Sessions.Deliver` to the clan's plugin sockets. The relay mints grants itself, as a notary: `internal/delivery/listeners/consent_listener.go` on `POST /v1/clans/{clanId}/claim` opens a correlation through `internal/identity/coordinators/consent_coordinator.go`, fans a `claim_consent_request` to the clan's plugin sockets, and when an owner or deputy owner confirms — rank checked by `internal/identity/policies/rank_policy.go` — signs a grant and returns it, holding the consumer's request open across the consent window and then forgetting. The rsn-verify edge runs the same shape without minting a grant: `internal/delivery/listeners/rsn_listener.go` on `POST /v1/clans/{clanId}/verify` opens a correlation through `internal/identity/coordinators/rsn_coordinator.go`, fans an `rsn_verify_request` to the clan's plugin sockets, and when the in-game holder of the requested name confirms, correlates the responding socket's authenticated identity back to the caller as the `(rsn, accountHash)` proof. The design is fixed by the four positions in `documents/contexts/conduit.context.md`: traffic runs both ways and both directions are relays, payloads are never persisted, delivery is best-effort end to end, and the relay page is the one first-party surface and shows relay-wide figures alone.
<!-- /concern:overview -->

<!-- concern:use -->

## When to use

- Anything on the `plugin → clansocket → consumer` path: accepting a socket, gating a batch, folding tenancy, throttling, fanning out.
- Anything on the `consumer → clansocket → plugin` path: relaying a command the frozen plugin already accepts, authorised by a signed grant.
- Verifying a consumer's authority — a signed grant plus a possession proof — without any stored account or key.

## When NOT to use

- A configuration database: the relay verifies signed grants and keeps no accounts, keys or grants of its own.
- A table for anything payload-shaped: an event log, a retry queue, a projection, a cache.
- A per-member filter; roster and scope belong to the consumer.
- A command the plugin does not implement; that is a plugin release, never a relay addition.

<!-- /concern:use -->

<!-- concern:charts -->

## Architecture charts

Auto-generated structure, logical-flow, and dependency diagrams derived from the source AST live in [_generated.module-info/mermaid-charts.generated.md](./_generated.module-info/mermaid-charts.generated.md).
<!-- /concern:charts -->

<!-- concern:install -->

## Install

A workspace shell over a Go module: `go.mod` at this root declares the Go dependencies, and the `package.json` beside it carries no npm dependency. The `scripts` delegate to the Go toolchain so the module answers `npm run verify` like every other member.

## Quick start

```sh EXAMPLE: Run the relay's own gate
cd clansocket.project/clansocket.new/clansocket-go-app
npm run web && go build ./... && go vet ./... && go test ./...
```

<!-- /concern:install -->

<!-- concern:api -->

## API

No public API surface.
<!-- /concern:api -->

<!-- concern:config -->

## Configuration

`cmd/clansocket/main.go` reads the listen address from `CLANSOCKET_ADDR` and the relay signing key from `CLANSOCKET_SIGNING_SEED`, a base64url ed25519 seed; a bad or missing seed fails the boot. The ingest listener carries its freshness, dedup, throttle and read-limit windows, and the subscribe listener its buffer, auth timeout and heartbeat intervals, both constructed in `main.go`. The relay keeps no configuration store — a consumer's authority travels in its signed grant.
<!-- /concern:config -->

<!-- concern:deps -->

## Dependencies

A leaf — no runtime dependencies.
<!-- /concern:deps -->

<!-- concern:ai-context -->

## AI context

- Payloads touch no disk. A payload exists in memory for as long as it takes to forward; a subscriber that is not connected, or one behind on its channel, misses what arrived while it was gone, and that loss is counted rather than queued.
- Auth is stateless — the relay keeps no accounts, keys or grants, only its signing key from an env seed. Upstream, the game proves identity: `socket_listener.go` reads `accountHash`, `clanName` and `clanRank` off the identity frame and folds the clan name into the tenant key. Downstream, a signed grant proves the consumer: `grant_policy.go` signs and verifies an ed25519 grant and a possession proof.
- The subscribe edge on `GET /v1/clans/{clanId}/stream` runs a `{type:auth,grant}` then `{type:challenge,nonce}` then `{type:proof,signature}` handshake: it verifies the grant is genuine and for the path clan, then admits only a consumer that signs the nonce with the key its grant binds. A bad grant or proof returns `auth_fail`; a silent client closes 4001. Runtime `{type:subscribe}` / `{type:unsubscribe}` narrow the live filter, and a WebSocket ping control frame heartbeat drops a dead connection with a 1011 close.
- The command edge on `POST /v1/clans/{clanId}/commands` verifies the grant, a fresh timestamp, and a consumer signature over the body, then validates the type against the frozen plugin's vocabulary and delivers through `Sessions.Deliver`. There is no interactive nonce over HTTP, so the request signature plus the timestamp skew window is the possession proof.
- The claim notary mints grants: `internal/delivery/listeners/consent_listener.go` on `POST /v1/clans/{clanId}/claim` takes a consumer's public key, opens a correlation through `internal/identity/coordinators/consent_coordinator.go`, fans a numeric-id `claim_consent_request` to the clan's plugin sockets (409 if none is online), and long-polls until an owner or deputy owner confirms. `socket_listener.go` routes the upstream `claim_consent_response` to the coordinator, which checks the responder's live rank against `rank_policy.go` and the clan match, then signs a grant and hands it back on the held request. A `confirm` mints, a `reject` or a timeout does not.
- The rsn-verify notary proves name ownership without a grant: `internal/delivery/listeners/rsn_listener.go` on `POST /v1/clans/{clanId}/verify` takes a requested RSN, opens a correlation through `internal/identity/coordinators/rsn_coordinator.go`, fans a numeric-id `rsn_verify_request` to the clan's plugin sockets (409 if none is online), and long-polls until the holder confirms. `socket_listener.go` routes the upstream `rsn_verify_response` to the coordinator, which matches the responder's clan and its authenticated identity RSN (folded through `types.FoldRSN`) against the request, then returns the `(rsn, accountHash)` proof on the held request. A `confirm` resolves, a `reject` or a timeout does not.
- `internal/` is a governed root of the provider's own taxonomy; a file there is named `<name>_<concern>.go` under its concern folder and is placed by `npx taxonomy placement`, run from the provider tree.
- The command vocabulary is closed by the frozen plugin: read `ClanSocketConstants.java` and the `SocketCallback` dispatch in the plugin for the truth, never a document.

<!-- /concern:ai-context -->

<!-- concern:domains -->

## Domains

The software domains this package serves — declared in `_manifest.json` `domains`, from the controlled two-tier `@govlab/docs` software-domain vocabulary (`meta → sub`):

- **networking** — transport, websockets
- **security** — authentication, rate-limiting

<!-- /concern:domains -->

<!-- concern:disposal -->

## Disposal

- The relay is the provider product; removing it removes the provider. Its shape is retired only by a vision change.
- Remove the `workspaces` entry, the shell `package.json` and the manifest together with the module.

<!-- /concern:disposal -->

<!-- concern:metrics -->

---

experimental · 0 exports · 0 deps · 0 principles · 0 concepts
<!-- /concern:metrics -->

<!-- govlab.docs:footer changed="2026-10-17T14:20:40.448Z" -->

_Last generated: December, 21 2026 - 20:18 | Last changed: October, 17 2026 - 14:20_
