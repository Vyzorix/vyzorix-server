#!/usr/bin/env bash
#
# Regenerate every artifact that is derived from another one, in dependency order:
#
#   tooling/schema/*.cue   -> apps/api/openapi/schemas.go            (build_schemas.py)
#   handler annotations    -> apps/api/swag/{swagger.json,swagger.yaml,docs.go}   (swag)
#   swagger.json           -> apps/api/swag/openapi3.json            (build_openapi3.py)
#   openapi3.json          -> packages/API_Client/...zod.ts          (build_zod.py)
#   openapi3.json          -> generated SDK + React Query hooks      (orval + organize)
#   openapi3.json          -> e2e/selectors/vyzorix-selectors.cjs    (build_selectors.py)
#
# Usage:
#   bash tooling/codegen/run-codegen.sh            # regenerate in place
#   bash tooling/codegen/run-codegen.sh --check    # regenerate, then fail if anything changed
#
# The order is the contract: each step reads the previous step's output, so running
# them out of order (or only some of them) is what leaves the tree inconsistent.
# `--check` is the drift gate: it proves the committed artifacts are exactly what
# these generators produce, rather than trusting that someone ran them last time.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT"

# The generated paths, so the drift check looks only at artifacts and never at
# unrelated work in the tree.
GENERATED_PATHS=(
  apps/api/openapi/schemas.go
  apps/api/swag
  packages/API_Client/src/generated
  apps/VyzoriX_web/src/generated-rq
  e2e/selectors/vyzorix-selectors.cjs
)

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "error: $1 not found — $2" >&2
    exit 1
  fi
}

need python3 "required by the CUE, spec and selector generators"
need node "required by orval; run pnpm install first"
if ! [ -x node_modules/.bin/orval ]; then
  echo "error: node_modules/.bin/orval not found — run pnpm install" >&2
  exit 1
fi
# swag is a Go tool, not a repo dependency: the version is pinned because its
# output is compared byte-for-byte (see .github/workflows/ci.yml).
need swag "install the pinned version: go install github.com/swaggo/swag/cmd/swag@v1.16.6"

echo "==> CUE schemas -> apps/api/openapi/schemas.go"
python3 tooling/codegen/build_schemas.py

echo "==> handler annotations -> apps/api/swag"
(cd apps/api && swag init -g cmd/api/api_main.go --parseDependency --quiet --output ./swag)

echo "==> swagger -> openapi3"
python3 tooling/codegen/build_openapi3.py

echo "==> openapi3 -> zod"
python3 tooling/codegen/build_zod.py

echo "==> openapi3 -> TypeScript SDK + React Query hooks"
node_modules/.bin/orval --config orval.config.js
python3 tooling/codegen/organize_query_hooks.py

echo "==> openapi3 -> e2e selectors"
python3 tooling/codegen/build_selectors.py

if [ "${1:-}" = "--check" ]; then
  echo "==> drift check"
  # `git status --porcelain` rather than `git diff`: a newly generated file is
  # drift too, and `git diff` does not see untracked files.
  if [ -n "$(git status --porcelain -- "${GENERATED_PATHS[@]}")" ]; then
    echo "" >&2
    echo "error: generated artifacts were stale. The regeneration above is the fix — commit it." >&2
    git status --porcelain -- "${GENERATED_PATHS[@]}" >&2
    exit 1
  fi
  echo "generated artifacts are up to date"
fi
