# Service Accounts

A service account is an identity for automation. It is not a person — it is a
name your scripts, CI pipelines and integrations authenticate as. It lives in one
organization, holds its own tokens, and carries the same `action:scope`
permission model as a user, but it is deliberately **not** attached to any human.

That separation is the point. When a key leaks, you rotate the service account's
token without touching a person's credentials. When someone leaves, their user
account goes away and your automations keep running.

---

## The shape of it

Two levels: the account and its tokens.

**Service account** — the identity.

| Field | Meaning |
|:------|:--------|
| `name` | What the account is for — "nightly report job", "deploy bot". |
| `org_id` | The organization it belongs to. Required. |
| `enabled` | A disabled account's tokens stop authenticating. |
| `disabled_at`, `disabled_by`, `disabled_reason` | Why and by whom it was disabled. Cleared on re-enable. |
| `token_count` | Number of tokens. |

**Token** — a credential belonging to an account. An account can have several, so
each integration gets its own and can be revoked independently.

| Field | Meaning |
|:------|:--------|
| `name` | Label for this token. |
| `basic_role` | The org role the token acts as: `viewer`, `operator` or `admin`. |
| `roles` | Fixed-role grants, each with a `role` and a `scope`. |
| `scopes` | Coarse grants kept as the floor under the roles. |
| `expires_at` | Optional expiry. No expiry means it lives until revoked. |
| `key_prefix` | The visible, non-secret prefix (`vxyz_sa_…`). |
| `key_hash` | The stored hash. The full key is never stored. |
| `last_used_at` | When the token last authenticated. |

The token acts as `basic_role` **plus** its `roles`, each at its own scope — the
same evaluator a user's role uses, so there is one authorization model.

---

## The key is shown once

When you create or rotate a token, the response contains the **full key exactly
once**. After that only the prefix and hash exist. If you lose it, you rotate —
you do not recover.

A token is usable when it is valid, not expired, not revoked, and its account is
enabled. Any one of those failing means it authenticates nothing.

---

## Managing service accounts over REST

All routes require organization context.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/service-accounts` | List the org's accounts. |
| `POST` | `/v1/service-accounts` | Create an account. |
| `PATCH` | `/v1/service-accounts/:id` | Rename or enable/disable (with a reason). |
| `DELETE` | `/v1/service-accounts/:id` | Delete the account and its tokens. |
| `GET` | `/v1/service-accounts/roles` | The fixed roles this caller may grant. |
| `GET` | `/v1/service-accounts/:id/tokens` | List an account's tokens. |
| `POST` | `/v1/service-accounts/:id/tokens` | Mint a token — returns the key once. |
| `PATCH` | `/v1/service-accounts/:id/tokens/:token_id` | Change the token's roles/basic role. |
| `DELETE` | `/v1/service-accounts/:id/tokens/:token_id` | Revoke a token. |
| `POST` | `/v1/service-accounts/:id/tokens/:token_id/rotate` | Rotate — returns a new key once. |

Reading needs `service_accounts.read`; writing needs `service_accounts.write`,
scoped to `org:*`. The token list itself is management data, so it needs the
write grant: reading the account must not expose its credential fingerprints.

---

## How a token authenticates a request

A service-account token is presented like an API key (`X-API-Key` or
`Authorization: Bearer`). The tenant middleware recognises the `vxyz_sa_` prefix
and resolves it against the service-account token store instead of the user key
table. It checks that the account is enabled and the token usable, then attaches
the token's identity and permissions to the request.

From that point the request is evaluated exactly like any other scoped request:
the scoped RBAC engine checks the route's action against the token's grants.
Because there is no human, scope evaluation reads the token's own roles rather
than a membership row. An account belongs to exactly one organization.

---

## Rotation, expiry and leak scanning

- **Rotate** (`POST .../tokens/:token_id/rotate`) issues a fresh key and returns
  it once; the old key stops working immediately.
- **Expiry** is optional per token. The `sa-expiry-sweep` worker marks expired
  tokens unusable on its hourly run.
- **Leak scan** (`sa-leak-scan`, daily) looks for tokens that appear in public
  places and flags them for rotation.

Both workers are described in [Background Workers](BACKGROUND_WORKERS.md).

---

## Why this exists next to user API keys

User API keys hang off a person. That is the right default for a human driving
the dashboard, but automation should not borrow a person's identity — it makes
revocation messy, audit confusing, and offboarding dangerous.

Service accounts give automation its own lane: separate credentials, separate
rotation, separate audit. A token's `last_used_at` tells you when the automation
last ran; revoking it tells you it will not run again.
