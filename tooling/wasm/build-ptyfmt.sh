#!/usr/bin/env bash
#
# Build the terminal formatter for the browser.
#
# Local mode is the console talking to the phone's loopback port, so the server
# never sees those bytes and its formatting never runs. This compiles the *same*
# Go formatter (apps/api/internal/terminalformat) to WebAssembly so local mode
# shapes output identically — one implementation instead of two.
#
# The output is committed because the web build has no Go toolchain:
#
#   apps/VyzoriX_web/public/wasm/ptyfmt.wasm     the formatter
#   apps/VyzoriX_web/public/wasm/wasm_exec.js    the Go runtime shim
#
# Regenerate after changing internal/terminalformat, and verify with
# tooling/wasm/check-ptyfmt-parity.cjs (it replays the golden fixture through the
# wasm; every case must match).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT_DIR="$ROOT/apps/VyzoriX_web/public/wasm"
GO="${GO:-go}"

mkdir -p "$OUT_DIR"

echo "==> building ptyfmt.wasm"
(cd "$ROOT/apps/api" && GOOS=js GOARCH=wasm "$GO" build -trimpath -ldflags="-s -w" \
  -o "$OUT_DIR/ptyfmt.wasm" ./cmd/ptyfmt-wasm)

GOROOT="$("$GO" env GOROOT)"
echo "==> copying wasm_exec.js from $GOROOT"
cp "$GOROOT/lib/wasm/wasm_exec.js" "$OUT_DIR/wasm_exec.js"

ls -la "$OUT_DIR"

if [[ "${SKIP_PARITY:-0}" != "1" ]] && command -v node >/dev/null 2>&1; then
  echo "==> verifying the build against the golden fixture"
  node "$ROOT/tooling/wasm/check-ptyfmt-parity.cjs"
fi
