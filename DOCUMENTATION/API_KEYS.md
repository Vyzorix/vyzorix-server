# API Key System

API keys are for service-to-service authentication: CLI tools, automation
scripts and integrations that call the API without a browser session.

## Key structure

A key looks like `vxyz_<64 hex characters>` (`API_KEY_PREFIX` is `vxyz` by
default). Each record stores:

- **Name** — human label ("CI Pipeline", "Monitoring Agent").
- **Prefix** — the first 8 characters, stored in plaintext for display.
- **Hash** — argon2id over the full key. The salt is fixed on purpose: the key
  is 256 bits of random secret, so a per-record salt buys nothing and the fixed
  one makes lookup deterministic.
- **Signing secret** — derived from the full key for HMAC request signing.
- **Scope** — a permission string (`action:scope`), not a read/write/admin enum.
  Examples: `alerts.read:org:*`, `devices.write:org:*`.
- **Expiry** — optional; capped by `MaxExpiryDays`.
- **Usage** — request counter and a monthly creation limit.
- **Step-up exemption** — `step_up_exempt` lets an automation key skip a
  challenge it could never answer.
- **Active / revoked** — revocation is soft; permanent delete removes the row.

## Creating and managing keys

All routes live under `/v1/auth/api-keys` and require a session (or another
credential with the same permission). Sensitive operations require step-up.

| Method | Path | Does |
|:-------|:-----|:-----|
| `POST` | `/v1/auth/api-keys` | Create; returns the secret once. |
| `GET` | `/v1/auth/api-keys` | List (prefix, scope, usage, pagination). |
| `PATCH` | `/v1/auth/api-keys/:id` | Rename or change scope. |
| `POST` | `/v1/auth/api-keys/:id/rotate` | Replace the secret. |
| `DELETE` | `/v1/auth/api-keys/:id` | Revoke. |
| `DELETE` | `/v1/auth/api-keys/:id/permanent` | Delete the record. |

```json
POST /v1/auth/api-keys
{
  "name": "CI Pipeline",
  "scope": "devices.write:org:*",
  "expires_in_days": 90
}
```

The response carries `api_key` (the only time the full secret is shown),
`key_prefix`, `scope`, `expires_at` and `id`.

## Using a key

Send it in either header:

```
X-API-Key: vxyz_<64 hex>
Authorization: Bearer vxyz_<64 hex>
```

`TenantAPIKeyAuth` (`internal/api/middleware/tenant_api_key.go`):

1. Extracts the key (header first, then bearer).
2. Looks the record up by prefix and verifies the argon2id hash.
3. Rejects an inactive, revoked or expired key, or one past its monthly quota.
4. Sets the user, organisation and permission evaluator in the gin context.
5. Enforces the key's permission string against the route's required action.

A `vxyz_sa_…` token is resolved by the same middleware against the
service-account token store instead of the user key table.

## Authorization, not method matching

Keys do **not** map `read`/`write`/`admin` to HTTP methods. A key carries the
same `action:scope` permissions a role does, and every route declares the action
it needs. A key with `alerts.read:org:*` can read alerts and nothing else,
whatever the HTTP method.

## Rate limiting

Two limits apply:

- **Monthly quota** — the key's request counter; when exhausted the API answers
  `429`.
- **Per-minute limiter** — the same tenant rate limiter every request passes
  through (`RateLimitPerMin` / `TenantRateLimitMin`).

## Service accounts

Non-human identities with their own scoped tokens are documented in
[Service Accounts](SERVICE_ACCOUNTS.md). Their tokens use the `vxyz_sa_` prefix
and are resolved by the same middleware; they are not user API keys.

## Super-admin key management

Super admins of an organisation can inspect and revoke keys across its users:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/admin/api-keys` |
| `GET` | `/v1/admin/api-keys/user/:userId` |
| `GET` | `/v1/admin/api-keys/stats` |
| `GET` | `/v1/admin/api-keys/stats/user/:userId` |
| `DELETE` | `/v1/admin/api-keys/:keyId` |

The admin routes are organisation-scoped and guarded by `RequireSuperAdmin`.

## Audit

Key operations are audited: `api_key_created`, `api_key_updated`,
`api_key_revoked`, `api_key_rotated`, and `api_key_failed` for a failed
authentication attempt (prefix and reason, never the secret).
