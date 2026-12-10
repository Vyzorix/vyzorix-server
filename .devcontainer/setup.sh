#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# The Go module lives under apps/api, not at the repo root. Build here so the
# postStartCommand only has to launch the binary (a cold build can outlive the
# start lifecycle).
mkdir -p .local-dev/data .local-dev/bin .local-dev/public
(cd apps/api && go mod download && CGO_ENABLED=1 go build -o ../../.local-dev/bin/vyzorix-api ./cmd/api)
echo "Vyzorix API dependencies installed and the binary built."
