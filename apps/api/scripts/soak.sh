#!/usr/bin/env bash
set -uo pipefail

DEVICES=${DEVICES:-20000}
ORGS=${ORGS:-200}
CADENCE=${CADENCE:-10}
DURATION=${DURATION:-300}
SHARDS=${SHARDS:-10}
PORT=${PORT:-3200}
DIR=${DIR:-/tmp/vyz_soak}

cd "$(dirname "$0")/.." || exit 1
rm -rf "$DIR"
mkdir -p "$DIR"

export ENV=development NODE_ENV=development
export BIND_ADDR=127.0.0.1 PORT SHARD_COUNT=$SHARDS
export DATABASE_BACKEND=sqlite DATABASE_URL="$DIR/vyzorix.db"
export ALLOWED_ORIGINS='*'
export ENFORCE_HMAC=false
export JWT_SECRET=$(openssl rand -hex 32)
export SESSION_SECRET=$(openssl rand -hex 32)
export SERVER_API_TOKEN=$(openssl rand -hex 32)
export API_KEY_primary="vxyz_soak_$(openssl rand -hex 16)"

./bin/vyzorix > "$DIR/api.log" 2>&1 &
API_PID=$!
trap 'kill $API_PID 2>/dev/null' EXIT

for _ in $(seq 1 90); do
  if curl -sf "http://127.0.0.1:$PORT/health" > /dev/null; then break; fi
  sleep 1
done

python3 scripts/soak_seed.py "$DIR/vyzorix_shard_0.db" "$DEVICES" "$ORGS" > "$DIR/seed.json"

./bin/loadgen -base "ws://127.0.0.1:$PORT" -ids /tmp/vyz_soak_devices.txt \
  -n "$DEVICES" -interval "${CADENCE}s" -hold "${DURATION}s" > "$DIR/load.log" 2>&1

sleep 10
python3 scripts/soak_verify.py "$DIR"
