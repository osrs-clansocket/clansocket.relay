#!/usr/bin/env bash
set -euo pipefail

TARGET="wasm32-unknown-unknown"
PLACED="node_modules/.cache/wasm-bindgen/wasm-bindgen"
MODULE="target/$TARGET/insight/insight.wasm"
SERVED="$(dirname "${BASH_SOURCE[0]}")/../../../relay/presentation/assets/dist"

case "${1:-}" in
target)
	if [ ! -d "$(rustc --print target-libdir --target "$TARGET")" ]; then
		rustup target add "$TARGET"
	fi
	;;
bind)
	if [ -x "$PLACED" ]; then
		BINDER="$PLACED"
	elif ! BINDER="$(command -v wasm-bindgen)"; then
		echo "insight: not bound: wasm-bindgen is absent" >&2
		exit 2
	fi
	if [ ! -f "$MODULE" ]; then
		echo "insight: not bound: $MODULE is absent" >&2
		exit 2
	fi
	rm -rf "$SERVED"
	"$BINDER" --target web --no-typescript --out-dir "$SERVED" "$MODULE"
	printf 'import start from "./insight.js";\nawait start();\n' >"$SERVED/start.js"
	;;
*)
	echo "insight: usage: target | bind" >&2
	exit 2
	;;
esac
