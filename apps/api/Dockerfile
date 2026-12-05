# =============================================================================
# Vyzorix Update Server
# syntax=docker/dockerfile:1.7-labs

# =============================================================================
# Stage 1: Go Builder - Build the Go server binary
# =============================================================================
FROM golang:1.27.4 AS go-builder

WORKDIR /app

# Copy dependency files first for better layer caching
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download

# Copy source and build
COPY apps/api ./

# Build the Go server (from apps/api directory)
RUN CGO_ENABLED=1 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/vyzorix ./cmd/api

# =============================================================================
# Stage 2: Production — the Go API only.
#
# The console is not served from this container: the BFF proxy (see
# apps/proxy-server/Dockerfile) serves the web app and the SSR render, and the
# proxy is what terminates the browser session. This image therefore carries no
# Node runtime and no web bundle.
# =============================================================================
FROM ubuntu:24.04 AS production

# Build arguments for version info
ARG VERSION=unknown
ARG BUILD_DATE=unknown

# Update and install runtime dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        sqlite3 \
        tzdata \
        curl \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

# Create app user
RUN useradd -m -s /bin/bash appuser

# Labels
LABEL org.opencontainers.image.title="Vyzorix Update Server" \
      org.opencontainers.image.description="Production update server" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.vendor="Vyzorix"

WORKDIR /app

# Environment variables
ENV PORT=3000 \
    DATABASE_URL=/data/vyzorix.db \
    VYZORIX_API_DIR=/data \
    VYZORIX_BIN_DIR=/app/bin \
    VYZORIX_PUBLIC_DIR=/app/public \
    PATH=/app/bin:/usr/local/bin:$PATH

# Create directories
RUN mkdir -p /data /app/bin /app/public /app/logs && \
    chown -R appuser:appuser /app /data

# Copy binary
COPY --from=go-builder --chown=appuser:appuser /out/vyzorix /app/vyzorix

# Copy .env.example for default configuration
COPY .env.example /app/.env.example

# Make binary executable
RUN chmod +x /app/vyzorix

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:3000/health || exit 1

# Switch to non-root user
USER appuser

# Use exec form
ENTRYPOINT ["/app/vyzorix"]

# =============================================================================

