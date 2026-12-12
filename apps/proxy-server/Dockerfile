# =============================================================================
# Vyzorix BFF proxy — serves the console (static + SSR) and signs API calls.
#
# The web app belongs to this image, not to the Go API: the proxy renders the
# TanStack Start bundle in-process and forwards /v1, /api and /graphql to the API.
# The API container never sees a browser.
#
# Build: docker build -f apps/proxy-server/Dockerfile -t vyzorix-proxy .
# =============================================================================

# =============================================================================
# Stage 1: build the console bundle (client + server chunks)
# =============================================================================
FROM node:22-bookworm AS web-builder

# The console reports this as its version. Release builds pass the git tag
# (v0.0.01); a local build leaves it unset and the UI shows "dev".
ARG APP_VERSION=v0.1.1
ENV VITE_APP_VERSION=$APP_VERSION

RUN npm install -g pnpm@9

WORKDIR /app

# Whole workspace: the web app imports the workspace packages (@vyzorix/ui,
# @vyzorix/api-client), so a filtered install would not resolve them.
COPY . .

RUN pnpm install --frozen-lockfile
RUN pnpm --filter @vyzorix/vyoriX run build

# =============================================================================
# Stage 2: runtime — Node + the proxy sources + the built bundle
# =============================================================================
FROM node:22-bookworm-slim AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

WORKDIR /app

# The SSR bundle imports react, @tanstack/*, @emotion/css and friends at runtime;
# it does not import the build toolchain that produced it. Installing the whole
# workspace manifest here would put vite/turbo/orval (and their CVEs) in a
# production image that never runs them, so the runtime dependencies are declared
# on their own in ssr-package.json.
COPY apps/proxy-server/ssr-package.json /app/package.json
RUN npm install --omit=dev --ignore-scripts --legacy-peer-deps

# The proxy itself: plain CommonJS, no runtime dependencies of its own.
COPY apps/proxy-server /app/apps/proxy-server

# Sessions live on a volume, but the directory has to exist and be writable by the
# unprivileged user the container runs as: a root-owned .sessions makes every
# login silently fail to persist.
RUN mkdir -p /app/apps/proxy-server/.sessions \
    && chown -R node:node /app/apps/proxy-server

# The built console. The proxy looks for dist/client (static) beside
# dist/server/server.js (the render entry) under WEB_APP_DIR.
COPY --from=web-builder /app/apps/VyzoriX_web/dist /app/apps/VyzoriX_web/dist

ENV NODE_ENV=production \
    PROXY_PORT=12000 \
    WEB_APP_DIR=/app/apps/VyzoriX_web \
    API_TARGET=http://vyzorix-api:3000

EXPOSE 12000

# The proxy answers / with the rendered document once the bundle exists, which is
# the cheapest true readiness signal (a proxied /health only proves the API is up).
HEALTHCHECK --interval=30s --timeout=10s --start-period=15s --retries=3 \
    CMD curl -fsS http://localhost:12000/ -o /dev/null || exit 1

USER node

WORKDIR /app/apps/proxy-server

CMD ["node", "vyzorix-proxy-server.cjs"]
