# clansocket.relay

The relay of [ClanSocket](https://clansocket.com) carries live Old School RuneScape events from the RuneLite plugin to the services that a player or a clan approved. It forwards each event as it arrives and writes none to disk.

| Folder | Holds |
|---|---|
| `relay` | the server in Go. Its [README](relay/README.md) explains each part, the settings and a trial run on one machine |
| `insight` | the page the server shows, in Rust for the browser |
| `brand` | the pictures the icons are made from |

## Download

The [releases](https://github.com/osrs-clansocket/clansocket.relay/releases) hold the built server for Linux and Windows on x86-64, with the licences of the libraries in it.

## Build

It needs Go 1.27.5, Rust through `rustup` and `wasm-bindgen` 0.2.131. The page comes first, as the server embeds it.

```sh
cargo install wasm-bindgen-cli --version 0.2.131 --locked
cargo test --locked -p insight
bash insight/runtime/entrypoints/insight.entrypoint.sh target
cargo build --locked --profile insight --target wasm32-unknown-unknown -p insight
bash insight/runtime/entrypoints/insight.entrypoint.sh bind
cd relay
go test ./...
go build -o dist/clansocket ./runtime/server/entrypoints
```

## Privacy

The [privacy statement](https://clansocket.com/#privacy) of the live service says which data passes the relay and what is stored.

## Contribute

[CONTRIBUTING.md](CONTRIBUTING.md) says how to report a bug or propose a change, and [SECURITY.md](SECURITY.md) how to report a weakness in private. The [workspace](https://github.com/osrs-clansocket/clansocket) fetches this repository with the other parts of ClanSocket.

## Licence

BSD-2-Clause, in [LICENSE](LICENSE). The page's two typefaces are under the SIL Open Font License, with their notices in `relay/presentation/assets`.
