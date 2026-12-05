# Cross-tenant isolation probes

Live, end-to-end checks that one tenant cannot reach another tenant's data. They
talk to a running server over HTTP; they are not unit tests.

## Why these exist

A batch of resolvers read the `organizationId` **argument** and passed it straight
to the service, while the middleware only validated membership for the organization
in the URL. A caller authenticated for org A could pass `organizationId=org B` and
read or mutate org B's alert rules, contact points, service accounts and
annotations.

The GraphQL transport those resolvers lived in was removed on 2026-12-05; the
probes now guard the REST surface, where the organization comes from
`X-Organization-ID` and every handler re-checks membership. They are worth running
against any change that touches org scoping.

## Run

```bash
# 1. Build and start the server on a throwaway SQLite DB.
cd apps/api
CGO_ENABLED=1 go build -o /tmp/vyzorix-api ./cmd/api
ENVIRONMENT=development DATABASE_BACKEND=sqlite \
  DATABASE_URL="/tmp/vyzdata/vyzorix.db?mode=rwc" \
  API_KEY_primary="vxyz-bootstrap-key-1234567890" \
  JWT_SECRET="dev-jwt-secret-32-chars-minimum!!" \
  SESSION_SECRET="dev-session-secret-32-chars-min!!" \
  SERVER_API_TOKEN="dev-server-token" PORT=3000 \
  SSR_ENABLED=false ENFORCE_HMAC=false \
  /tmp/vyzorix-api &

# 2. Seed two tenants into the same DB (needs: pip install argon2-cffi).
python3 e2e/security/seed-tenants.py /tmp/vyzdata/vyzorix.db

# 3. Probe.
python3 e2e/security/cross-tenant-probe.py     # REST path
python3 e2e/security/subscription-probe.py     # WebSocket subscription path
```

Both exit 0 when every probe behaves correctly. The subscription probe needs
`pip install websockets`.

proxied to the (absent) SSR server and returns 307 before reaching the API.

## Reading the results

the JSON `errors` array with `data` nulled. A probe passes when the response is a
denial *and* carries no data. The controls (each tenant reading its own org) must
succeed, which is what stops a blanket "deny everything" from looking like a pass.

## Negative control

Verified by reverting each fix and re-running:

- Resolver fix reverted (`git checkout <pre-fix> -- ...resolver/query_resolver.go ...resolver/mutation_resolver.go`):
  `cross-tenant-probe.py` reports 4/8, with the cross-org reads returning
  `{"data":{"serviceAccounts":[]}}` and friends to the wrong tenant.
- Subscription fix reverted (`git checkout <pre-fix> -- ...subscription/subscription_client.go`):
  `subscription-probe.py` reports 2/4, with the cross-org subscriptions returning
  `{"type":"next",...}` - i.e. the subscription was established rather than rejected.

With both fixes in place, 8/8 and 4/4 pass.
