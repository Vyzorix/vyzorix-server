# Authentication & Sessions

The server accepts three kinds of credential:

| Credential | Used by | Where |
|:-----------|:--------|:------|
| Session cookie (`vyz_session`) | Browsers | `/v1/auth/login`, `/v1/auth/login/tokens` |
| JWT access + refresh tokens | Mobile, CLI, automation | `POST /v1/auth/login/tokens` |
| API keys | Service-to-service, scripts | `Authorization: Bearer vxyz-…` |

All three resolve to the same user identity and go through the same permission
evaluator.

## Browser login

`POST /v1/auth/login` (public, CSRF token required):

1. Looks the user up by email and verifies the argon2id hash. A missing user
   still runs a dummy verification so the response time does not reveal whether
   the account exists.
2. Rejects an unverified email (`email_not_verified`).
3. If the user has MFA enrolled, or the organisation requires MFA, the response
   carries `requires_mfa: true` and a short-lived **MFA challenge token** bound
   to the password step. No session is created yet.
4. Otherwise it creates a session, sets the `vyz_session` cookie, resolves the
   organisation (auto-select or a blocked-org response) and audits the login.

The second factor is completed with `POST /v1/auth/mfa/verify` (public, rate
limited, lockout aware) — the route cannot sit behind the session cookie because
the cookie does not exist until the code is accepted.

### Step-up

Sensitive actions (revoking sessions, disabling MFA, rotating the webhook
secret, API-key management, destructive device actions) require a fresh proof
even inside an authenticated session.

`POST /v1/auth/step-up/request` with the action name returns a challenge and the
`methods` the server will accept. `POST /v1/auth/step-up/verify` completes it
with a TOTP or backup code; passkeys use
`POST /v1/auth/step-up/webauthn/{begin,finish}`.

Method selection is user-agent aware: an Android client with a registered
passkey is offered `webauthn` first and no email; a desktop or unknown client is
offered email first plus `totp`/`backup_code`; a user with no MFA is offered
`email` and `mfa_enroll`. An email failure is fatal only when there is no
authenticator fallback.

## Password hashing

argon2id with the OWASP 2023 parameters: 64 MB memory, 3 iterations, 4 lanes,
16-byte salt, 32-byte key. The stored form is
`$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>` with unpadded base64.

## Sessions

Sessions live in `auth_sessions`. Each row has the user, expiry (default 24h,
`JWT_DURATION_HOURS`), `MFAVerifiedAt`, a per-session signing key, the selected
organisation, device fingerprint and last-activity timestamp.

The cookie holds an AES-GCM-encrypted session id, not the raw id. The session
manager handles encryption, cookie creation and rotation.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/auth/sessions` | List the user's sessions. |
| `GET` | `/v1/auth/sessions/concurrent` | Concurrent-session summary. |
| `GET` | `/v1/auth/sessions/:id` | Read one session. |
| `DELETE` | `/v1/auth/sessions/:id` | Revoke one (step-up: `sessions`). |
| `DELETE` | `/v1/auth/sessions` | Revoke all except the current one. |
| `POST` | `/v1/auth/sessions/revoke-all` | Revoke every session/device. |

## Cookies and CSRF

`vyz_session` and `_csrf` are `HttpOnly`, `Secure`, `SameSite=Strict`.

CSRF is the double-submit pattern: the client reads the `_csrf` cookie and sends
it in `X-CSRF-Token`; the server verifies the pair. Every state-changing request
on a browser session needs it. API keys and JWTs are not sent automatically by
the browser, so they bypass CSRF.

## MFA

Three factors are supported: TOTP, single-use backup codes, and WebAuthn
passkeys.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/auth/mfa/status` | Enrolment state and method list. |
| `POST` | `/v1/auth/mfa/enroll` | Start TOTP enrolment (secret + QR). |
| `POST` | `/v1/auth/mfa/verify-setup` | Confirm the first code. |
| `POST` | `/v1/auth/mfa/disable` | Disable MFA (step-up: `mfa-disable`). |
| `POST` | `/v1/auth/mfa/verify-backup` | Verify a backup code. |
| `POST` | `/v1/auth/mfa/regenerate-backup-codes` | New backup codes (step-up). |
| `POST` | `/v1/auth/mfa/verify` | Complete a login challenge (public). |

A browser that completes a code is trusted for the user's
`trusted_browser_days` window (default 30, 1–3650), so the same device is not asked
again. The trust lives in `known_devices.trusted_until`, not in a separate cookie.

SSO sign-in is treated as the second factor: Google, GitHub and organisation OIDC
already authenticated the person, so the callbacks issue a session with
`MFAVerifiedAt` set and trust the device. Set `MFA_TRUST_SSO=false` to require the
app TOTP step after SSO as well; the OAuth and OIDC callbacks then issue a challenge
and redirect to `/login?mfa_challenge=…`.

Passkeys:

| Method | Path | Does |
|:-------|:-----|:-----|
| `POST` | `/v1/auth/webauthn/register/begin` | Start registration. |
| `POST` | `/v1/auth/webauthn/register/finish` | Store the credential. |
| `GET` | `/v1/auth/webauthn/credentials` | List passkeys. |
| `DELETE` | `/v1/auth/webauthn/credentials/:id` | Remove a passkey. |

The public-key options are passed through as opaque JSON: the browser's
`PublicKeyCredential*Options` types are authoritative.

## Known browsers and login notifications

Every login records a device fingerprint built from IP, User-Agent,
`Accept-Language` and `Accept-Encoding`. Known devices are persisted in
`known_devices` / `known_device_signals` (bounded to 50 devices per user and 20
signals per device), so a device stays known across restarts.

An unrecognised device triggers a "new device" email. The devices surface lets a
user list, trust, block, forget or report a browser:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/auth/devices` |
| `DELETE` | `/v1/auth/devices/:id` (step-up) |
| `POST` | `/v1/auth/devices/:id/trust` (step-up) |
| `DELETE` | `/v1/auth/devices/:id/trust` |
| `POST` | `/v1/auth/devices/:id/block` (step-up) |
| `DELETE` | `/v1/auth/devices/:id/block` |
| `POST` | `/v1/auth/devices/:id/report` |

Recent security events (logins, MFA changes, session revocations) are listed at
`GET /v1/auth/security/activity`.

## Account lockout

Five failed attempts (configurable) lock the account for a duration. State lives
in `account_lockouts`; the login middleware checks and records it. A locked
account gets `429` with `retry_after`. `GET /v1/auth/lockout/status` reports the
current state. Instance-wide lockout management lives under `/v1/instance`
(`admin.lockout`) because locking a person out of the deployment is not contained
by one organisation.

## OAuth login

Google and GitHub are supported for "Sign in with…". The browser is sent to the
provider, the callback (`/v1/auth/google/callback`, `/v1/auth/github/callback`)
exchanges the code, and the server finds or creates the account. State is stored
in `oauth_states` (encrypted, 10-minute expiry) to prevent CSRF.

Public registration and OAuth still create **accounts**; **organisation
membership is invitation-only**. Only accepting an invitation adds a member.

Slack and PagerDuty also use OAuth, but as account **link-ups** from an
authenticated session, not as login. Their callbacks identify the user through a
one-time state; PagerDuty carries a PKCE verifier in `provider_oauth_states`.

## API keys

API keys are managed under `/v1/auth/api-keys` and are scoped by a permission
string (`action:scope`, e.g. `alerts.read:org:*`), not a read/write/admin enum.

| Method | Path | Does |
|:-------|:-----|:-----|
| `POST` | `/v1/auth/api-keys` | Create (returns the secret once). |
| `GET` | `/v1/auth/api-keys` | List (prefix, scope, usage). |
| `PATCH` | `/v1/auth/api-keys/:id` | Rename / change scope. |
| `POST` | `/v1/auth/api-keys/:id/rotate` | Rotate the secret. |
| `DELETE` | `/v1/auth/api-keys/:id` | Revoke. |
| `DELETE` | `/v1/auth/api-keys/:id/permanent` | Delete the record. |

Each key has a prefix (`API_KEY_PREFIX`, `vxyz-` by default), an optional expiry,
a per-month creation limit, request counting and an optional `step_up_exempt`
flag for automation that cannot answer a step-up challenge. Keys are stored as
argon2id hashes; the secret is shown once at creation.
