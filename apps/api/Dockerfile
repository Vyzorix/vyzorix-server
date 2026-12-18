# syntax=docker/dockerfile:1.7-labs
# =============================================================================
# Vyzorix Update Server — production image (Go API only)
#
# The console (static + SSR) is served by apps/proxy-server/Dockerfile; this
# image never sees a browser. Only non-secret production defaults are baked in.
#
# Secrets (JWT_SECRET, SESSION_SECRET, DEVICE_SECRET, API_KEY_primary,
# SERVER_API_TOKEN, TURSO_AUTH_TOKEN, ...) and optional notification-channel
# credentials (VAPID_*, FIREBASE_*, BREVO_*, SLACK_*, PAGERDUTY_*, OPSGENIE_*)
# are supplied at runtime and are deliberately NOT set here.
# =============================================================================

# -----------------------------------------------------------------------------
# Stage 1: build the Go binary (CGO on, for the SQLite driver)
# -----------------------------------------------------------------------------
FROM golang:1.27.4 AS go-builder

WORKDIR /app

COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download

# go-libsql ships a prebuilt static lib with LLVM LTO sections (.llvmbc) that
# Go 1.27's linker rejects, and its bundled sqlite3_* symbols collide with
# mattn/go-sqlite3 (the local sqlite backend). Strip the LTO sections and rename
# the bundled sqlite symbols so both drivers coexist in one binary.
RUN set -eux; \
    for f in "$(go env GOMODCACHE)"/github.com/tursodatabase/go-libsql@*/lib/"$(go env GOOS)"_"$(go env GOARCH)"/libsql_experimental.a; do \
        chmod u+w "$f"; \
        d="$(mktemp -d)"; \
        ( cd "$d"; \
          ar x "$f"; \
          for o in *.o; do objcopy --remove-section=.llvmbc --remove-section=.llvmcmd "$o" 2>/dev/null || true; done; \
          for o in *.o; do \
            syms="$(nm "$o" 2>/dev/null | awk '{print $NF}' | grep -E '^sqlite3' | sort -u || true)"; \
            args=""; \
            for s in $syms; do args="$args --redefine-sym $s=gl_$s"; done; \
            if [ -n "$args" ]; then objcopy $args "$o" 2>/dev/null || true; fi; \
          done; \
          ar rcs "$f" *.o; \
        ); \
        rm -rf "$d"; \
    done

COPY apps/api ./

RUN CGO_ENABLED=1 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/vyzorix ./cmd/api

# -----------------------------------------------------------------------------
# Stage 2: minimal production runtime
# -----------------------------------------------------------------------------
FROM ubuntu:24.04 AS production

ARG VERSION=v0.1.1
ARG BUILD_DATE=unknown

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        sqlite3 \
        tzdata \
        curl \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

RUN useradd -m -s /bin/bash appuser

LABEL org.opencontainers.image.title="Vyzorix Update Server" \
      org.opencontainers.image.description="Production update server" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.vendor="Vyzorix"

WORKDIR /app

# --- Non-secret production defaults ------------------------------------------
# These are safe to bake in. Anything secret or channel-specific is provided by
# the deployment (see .env / Northflank environment), never here.
ENV PORT=3000 \
    BIND_ADDR=0.0.0.0 \
    NODE_ENV=production \
    DATABASE_BACKEND=auto \
    DATABASE_URL=/data/vyzorix.db \
    SHARD_COUNT=1 \
    VYZORIX_API_DIR=/data \
    VYZORIX_BIN_DIR=/app/bin \
    VYZORIX_PUBLIC_DIR=/app/public \
    ENFORCE_HMAC=true \
    MAX_DEVICES_PER_ESTATE=100 \
    MAX_DEVICES_PER_ORGANIZATION=500 \
    WS_MAX_CONNECTIONS=40000 \
    PATH=/app/bin:/usr/local/bin:$PATH

RUN mkdir -p /data /app/bin /app/public /app/logs \
    && chown -R appuser:appuser /app /data

COPY --from=go-builder --chown=appuser:appuser /out/vyzorix /app/vyzorix
COPY .env.example /app/.env.example

RUN chmod +x /app/vyzorix

EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:3000/health || exit 1

USER appuser

ENTRYPOINT ["/app/vyzorix"]
