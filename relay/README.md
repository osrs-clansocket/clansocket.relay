<!-- govlab.docs: generated from _manifest.json — edit the manifest, run "npm run docs:generate"; do not edit this generated file. -->

# @clansocket/go-app

<!-- concern:overview -->

## Purpose

`cmd/clansocket/` is the one binary: it builds the batch counters and the session store, starts the socket listener on `/data`, and serves a `/metrics` snapshot — and today it forwards accepted batches to a discard sink, so the ingest and gating path is wired while the consumer fan-out is not yet. `internal/ingest/` is the plugin-facing side — the socket accept, the telemetry guard a batch must pass, tenancy from the identity frame, per-socket throttling, the dedup cache, the batch counters and the session store — laid out as concern folders (`caches`, `constants`, `counters`, `factories`, `guards`, `listeners`, `stores`, `throttling`, `types`) under the one governed root the provider's `taxonomy.config.mjs` declares. `internal/identity/` holds the rank authority under `internal/identity/policies/`, whose `Authority.MayAuthorize` gates a clan, the consent-request store and the grant store under `internal/identity/stores/`, where a grant is per clan and per consumer and carries its own per-stream allowlist, plus their types. Every store is an in-memory map guarded by a mutex today; the Postgres persistence the provider's `CLAUDE.md` describes is the design, not yet in this code. The design is fixed by the four positions in `clansocket.project/CLAUDE.md`: traffic runs both ways and both directions are relays, payloads are never persisted while configuration and identity are, delivery is best-effort end to end, and the two first-party surfaces are about access rather than data.
<!-- /concern:overview -->

<!-- concern:use -->

## When to use

- Anything on the `plugin → clansocket → consumer` path: accepting a socket, gating a batch, resolving tenancy, throttling, fanning out.
- Anything on the `consumer → clansocket → plugin` path: relaying a command the frozen plugin already accepts.
- The persisted tier — accounts, keys, allowlists, grants, clan claims and the audit of grant changes.

## When NOT to use

- A table for anything payload-shaped: an event log, a retry queue, a projection, a cache — each reopens a position the design forbids and needs a user decision first.
- A per-member filter; consent and scope belong to the consumer.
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
cd clansocket.project/clansocket-go-app
go build ./... && go vet ./... && go test ./...
```

<!-- /concern:install -->

<!-- concern:api -->

## API

No public API surface.
<!-- /concern:api -->

<!-- concern:config -->

## Configuration

The listener is constructed with its freshness window, dedup window, throttle bucket size and refill, sockets-per-hash cap and read limit in `cmd/clansocket/main.go`; the address comes from the `CLANSOCKET_ADDR` environment variable. Every store is an in-memory map today; the Postgres persistence, the once-per-connection config read and the signing keypair the provider's `CLAUDE.md` describes are the design the relay is built toward.
<!-- /concern:config -->

<!-- concern:deps -->

## Dependencies

A leaf — no runtime dependencies.
<!-- /concern:deps -->

<!-- concern:ai-context -->

## AI context

- Payloads touch no disk. A payload exists in memory for as long as it takes to forward; a subscriber that is not connected misses what arrived while it was gone, and that boundary is the design.
- The fan-out to consumers is not wired yet — `main.go` forwards accepted batches to a discard sink — so a change on the consumer-facing side is building the sink, not modifying an existing one.
- Every store is an in-memory map guarded by a mutex; Postgres via pgx is the design, and a config or identity claim that assumes a database is describing the target rather than the code.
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

<!-- govlab.docs:footer changed="2026-09-18T11:43:15.435Z" -->

_Last generated: September, 18 2026 - 15:02 | Last changed: September, 18 2026 - 11:43_
