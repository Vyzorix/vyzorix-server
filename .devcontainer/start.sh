#!/usr/bin/env bash
# Runs the Vyzorix API on :3000 for a Codespaces stopgap host.
#
# Codespaces secrets (Settings -> Codespaces -> Secrets) must provide:
#   JWT_SECRET, SESSION_SECRET, SERVER_API_TOKEN, API_KEY_PRIMARY,
#   SERVER_SIGNING_KEY   (the P-256 PKCS#8 PEM from the secret backup)
#
# To keep the existing device/org rows, also set the main database:
#   TURSO_DB_URL, TURSO_AUTH_TOKEN
# Without those the script uses a fresh SQLite DB, which has no registered
# devices — a device would have to enroll again.
set -euo pipefail
cd "$(dirname "$0")/.."

: "${JWT_SECRET:?set JWT_SECRET as a Codespaces secret}"
: "${SESSION_SECRET:?set SESSION_SECRET as a Codespaces secret}"
: "${SERVER_API_TOKEN:?set SERVER_API_TOKEN as a Codespaces secret}"
: "${API_KEY_PRIMARY:?set API_KEY_PRIMARY as a Codespaces secret}"
if [ -z "${SERVER_SIGNING_KEY:-}" ] && [ -z "${SERVER_SIGNING_KEY_B64:-}" ]; then
  echo "set SERVER_SIGNING_KEY or SERVER_SIGNING_KEY_B64 as a Codespaces secret" >&2
  exit 1
fi

export PORT=3000
export NODE_ENV=production
export GIN_MODE=release
export SSR_ENABLED=false
export API_KEY_primary="$API_KEY_PRIMARY"
export REQUIRE_MFA_FOR_CRITICAL=false
export VYZORIX_API_DIR="$PWD/.local-dev"
export VYZORIX_BIN_DIR="$PWD/.local-dev/bin"
export VYZORIX_PUBLIC_DIR="$PWD/.local-dev/public"

# The console that consumes this API. Override with CONSOLE_URL.
CONSOLE_URL="${CONSOLE_URL:-https://work-1-undleodaitqlhohh.prod-runtime.all-hands.dev}"
export FRONTEND_URL="$CONSOLE_URL"
export ALLOWED_ORIGINS="$CONSOLE_URL,http://localhost:12000,http://127.0.0.1:12000"
if [ -n "${CODESPACE_NAME:-}" ]; then
  export BASE_URL="https://${CODESPACE_NAME}-3000.app.github.dev"
  export ALLOWED_ORIGINS="$ALLOWED_ORIGINS,$BASE_URL"
fi

mkdir -p .local-dev/data .local-dev/bin .local-dev/public
if [ -n "${SERVER_SIGNING_KEY_B64:-}" ]; then
  printf '%s' "$SERVER_SIGNING_KEY_B64" | base64 -d > .local-dev/server-signing-key.pem
else
  printf '%s\n' "$SERVER_SIGNING_KEY" > .local-dev/server-signing-key.pem
fi
chmod 600 .local-dev/server-signing-key.pem
export SERVER_SIGNING_KEY_PATH="$PWD/.local-dev/server-signing-key.pem"

if [ -n "${TURSO_DB_URL:-}" ] && [ -n "${TURSO_AUTH_TOKEN:-}" ]; then
  export DATABASE_BACKEND=libsql
else
  export DATABASE_BACKEND=sqlite
  export DATABASE_URL="${DATABASE_URL:-$PWD/.local-dev/data/vyzorix.db}"
fi

if curl -sf http://localhost:3000/health >/dev/null 2>&1; then
  echo "Vyzorix API is already running on :3000"
  exit 0
fi

if [ ! -x .local-dev/bin/vyzorix-api ]; then
  (cd apps/api && CGO_ENABLED=1 go build -o ../../.local-dev/bin/vyzorix-api ./cmd/api)
fi

# setsid detaches the server from the lifecycle shell, so a postStartCommand
# that exits does not take the API down with it.
setsid ./.local-dev/bin/vyzorix-api > .local-dev/api.log 2>&1 < /dev/null &
echo "Vyzorix API started on :3000 (pid $!)"
