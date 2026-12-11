# Deploying Vyzorix on Northflank (manual)

Two long-running services from this repo, both built with **build context = repo root**:

| Service | Dockerfile | Port | Exposure | Role |
|---|---|---|---|---|
| `vyzorix-api` | `apps/api/Dockerfile` | `3000` | **internal** | Go API (`/v1`, `/api`, `/health`) |
| `vyzorix-proxy` | `apps/proxy-server/Dockerfile` | `12000` | **public HTTP** | Serves the console (SSR + static) and proxies to the API |

Browser → `vyzorix-proxy:12000` → `vyzorix-api:3000`. Northflank terminates TLS, so no nginx.

## Public host

The public host is the dnshe subdomain **`api-vyzorix.de5.net`**, attached to the
**proxy** service. Northflank provisions TLS automatically.

- In Northflank: `vyzorix-proxy` → **Domains** → Add custom domain → `api-vyzorix.de5.net`.
- At dnshe (the `de5.net` zone): add the **CNAME** Northflank shows (→ the service's
  `*.northflank.app` target).
- `BASE_URL`, `FRONTEND_URL`, `ALLOWED_ORIGINS` use `https://api-vyzorix.de5.net`.

## Environment

Templates (no secrets, placeholders only):

- `deploy/northflank/api.env.example` → `vyzorix-api`
- `deploy/northflank/proxy.env.example` → `vyzorix-proxy`

Fill real values from your secret store. `SERVER_API_TOKEN` must be **identical** on both.

## Ports, health, volumes

| Service | Port setting | Health check | Volume |
|---|---|---|---|
| `vyzorix-api` | `3000` internal | `GET /health` | `/data` (SQLite, and `server-signing-key.pem`) |
| `vyzorix-proxy` | `12000` public | `GET /` | `/app/apps/proxy-server/.sessions` |

## Database

`DATABASE_BACKEND=turso` with `TURSO_DB_URL` + `TURSO_AUTH_TOKEN` (recommended), or
`sqlite` with `DATABASE_URL=/data/vyzorix.db` and a persistent `/data` volume.
`SHARD_COUNT=1` for a first deploy.

**Migrations run at API startup**; the API refuses to start if one fails.

## Deploy order

1. Deploy `vyzorix-api` (internal), wait until healthy.
2. Deploy `vyzorix-proxy` (public), attach `api-vyzorix.de5.net`.
3. Set the public URL on the API (`BASE_URL`/`FRONTEND_URL`/`ALLOWED_ORIGINS`) and redeploy.

## First admin

Set `VYZORIX_INSTANCE_ADMINS=you@example.com`, then sign up in the console with that
email; the reconciler promotes the account to instance admin.

## Signing key

The server signing key (P-256 PKCS8) must match the key pinned in the APK. Put the PEM on
the API's `/data` volume at `/data/server-signing-key.pem` (`SERVER_SIGNING_KEY_PATH`), or
set `SERVER_SIGNING_KEY` inline. Unset disables keypair signing (the API still starts).

## Gotchas

- `BIND_ADDR=0.0.0.0` on the API (baked into the image; keep it).
- `SHARD_COUNT` is required; use `1`.
- Give the proxy build ≥4 GB (it runs `pnpm install` + `vite build`).
- SQLite needs a persistent `/data` volume or data is lost on redeploy.
