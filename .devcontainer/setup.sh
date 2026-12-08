#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# The Go module lives under apps/api, not at the repo root.
(cd apps/api && go mod download)
mkdir -p .local-dev/data .local-dev/bin .local-dev/public
echo "Vyzorix API dependencies installed."
