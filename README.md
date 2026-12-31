# clansocket.relay

The relay of [ClanSocket](https://clansocket.com) carries live Old School RuneScape events from the RuneLite plugin to the services that a player or a clan approved. It forwards each event as it arrives and writes none to disk.

| Folder | Holds |
|---|---|
| `relay` | the server in Go. Its [README](relay/README.md) explains each part, the settings and a trial run on one machine |
| `insight` | the page the server shows, in Rust for the browser |
| `brand` | the pictures the icons are made from |

## Build

It needs Go 1.27.5, Rust through `rustup` and `wasm-bindgen` 0.2.131. The page comes first, as the server embeds it.

```sh
cargo install wasm-bindgen-cli --version 0.2.131 --locked
bash insight/runtime/entrypoints/insight.entrypoint.sh target
cargo build --locked --profile insight --target wasm32-unknown-unknown -p insight
bash insight/runtime/entrypoints/insight.entrypoint.sh bind
cd relay
go test ./...
go build -o dist/clansocket ./runtime/server/entrypoints
```

## Contribute

This repository is a copy, written from the project's own workspace. An accepted change is made there and arrives here with the next copy. Open an issue or a pull request here to propose one.

The repository [clansocket](https://github.com/osrs-clansocket/clansocket) fetches this one together with the other parts of ClanSocket.

## Licence

BSD-2-Clause, in [LICENSE](LICENSE). The page's two typefaces are under the SIL Open Font License, with their notices in `relay/presentation/assets`.
