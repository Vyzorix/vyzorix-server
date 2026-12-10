# Legal documents and consent — contract

Status: active. This document is the agreement between the product and the
deployment instance admin about what legal documents exist, who authors them, and how
consent is enforced. It is not legal advice.

## 1. Ownership and scope

The instance admin is the data controller of this deployment. The documents on
the Sign-in policy page are the instance admin's own
**Terms of Service** and **Privacy Policy**, not the software vendor's terms.
The product stores and enforces them; it does not author them.

Documents are deployment-wide. They are versioned and immutable. A version is
identified by `(kind, version)` and carries `title`, `body_html`, `body_md`,
`effective_at`, `content_hash`, `published_at` and the publisher. `kind` is a
closed set today: `terms`, `privacy`, `cookies` and `security`. Adding a kind is
a deliberate schema change, not free text.

The published body is HTML (`body_html`), uploaded by the instance admin and
sanitised on the way in. The service keeps a canonical plain-text copy
(`body_md`) for search, the consent hash and clients that do not render HTML.
Scripts, event handlers and active content are removed before storage.

## 2. Invariants

1. A published version never changes its text. Publishing new wording means a
   new version. The same version with different text or a different effective
   date is refused.
2. A version becomes current at `effective_at`. Before that it is scheduled and
   is not shown to users as an agreement.
3. A person may use the console only after accepting every current document.
   The server is authoritative; the client gate is the user experience.
4. Acceptance is recorded per user, per kind, per version, with the content
   hash, timestamp, IP address and user agent.
5. Machine credentials are not people. Device agents, tenant API keys, service
   accounts and deploy credentials are not blocked by an interactive consent
   gate; their compliance is handled at credential creation.
6. The consent screen sits outside the application shell. No navigation, no
   console queries and no console data render before it is satisfied.
7. A new version published while a person is signed in must surface the gate at
   the next request, without a page reload.
8. Declining consent means signing out. There is no partial access.

## 3. Enforcement matrix

| Caller | Consent gate | Why |
| --- | --- | --- |
| Cookie session (human) | enforced | The person can be shown a screen and can agree. |
| Tenant API key | exempt | No interactive session; blocking silently stops automations. |
| Service account | exempt | Same as an API key. |
| Deploy credential | exempt | Deployment automation, not a person. |
| Device agent | exempt | A terms update must not take devices offline. |
| Unauthenticated | not applicable | Only login, public legal and health routes are reachable. |

## 4. Targets

### T1 — Mid-session consent (implemented)

Acceptance criteria:

- Any query or mutation that fails with `AUTH_CONSENT_REQUIRED` notifies a
  single consent signal.
- The consent gate subscribes to the signal, refetches the pending documents and
  renders immediately.
- The current route is preserved; after accepting, the console resumes without a
  reload.
- The signal does nothing on the server or when no gate is mounted.

Tests: query-cache error triggers the signal; the gate refetches and renders.

### T2 — Explicit per-document acceptance (implemented)

Acceptance criteria:

- Each pending document has its own checkbox and its own acceptance request.
- “Accept and continue” stays disabled until every document is checked.
- Each document shows its title, version and effective date.
- A “Sign out” action ends the session and returns to `/login`.
- A failure on one acceptance leaves the remaining documents pending; retrying
  does not re-accept already recorded documents.

Tests: two documents, accept disabled until both checked, per-document POSTs,
sign-out called.

### T3 — Public legal page (implemented)

Acceptance criteria:

- `/legal` is reachable without a session and renders the current documents from
  the public `GET /v1/legal`.
- The landing and login pages link to `/legal`.
- The page shows title, version, effective date and body, and a link back to
  sign in.
- Authenticated visitors can read it too; it never requires consent.

Tests: public page renders published documents; login page exposes the link.

### T4 — Content hash (implemented)

Acceptance criteria:

- Every published version stores a SHA-256 over the exact agreement:
  length-prefixed `kind`, `version`, `title` and `body`.
- Every acceptance stores the hash of the version the person accepted.
- A legacy version without a hash is backfilled once by migration; an
  acceptance of a legacy version computes and stores the hash.
- The hash is stable across restarts and processes.

Tests: the hash is deterministic, changes with the body/version/title/kind, and
acceptance records the current version's hash.

### T5 — Machine-credential exemption (implemented)

Acceptance criteria:

- `RequireConsent` skips requests whose `auth_type` is `tenant_api_key`,
  `service_account` or `deploy_credential`, and requests with no user context
  (device agents).
- Human cookie sessions remain blocked with `AUTH_CONSENT_REQUIRED` and the
  pending document list.
- A nil legal service fails open (the middleware is optional in partial wiring);
  a consent-store failure fails closed for human sessions.

Tests: machine auth passes; human session is blocked; no user passes; store
failure returns 503.

### T6 — Acceptance at sign-up (implemented)

- The sign-up page shows the current documents with per-document checkboxes
  before the account is created.
- The accepted versions are stored in the browser session and replayed to
  `POST /auth/me/consents` immediately after sign-in.
- An account cannot reach the console without acceptance: the server's
  `RequireConsent` gate remains authoritative, and it still asks for any version
  whose replay failed or that was published in between.
- The post-login gate remains for existing accounts and new versions.

### T7 — Instance admin templates and metadata (implemented)

Acceptance criteria:

- The admin editor offers a starting template for each kind, clearly marked as a
  starting point and not legal advice.
- Templates include instance admin identity, contact, jurisdiction, authorized device
  access, terminal recording/audit, data categories, retention and
  subprocessors.
- Structured instance admin fields (legal name, contact, jurisdiction, DPA link) are
  edited on the Sign-in policy page, stored in `legal.instance_admin`, and shown on
  the public legal page and the consent screen.

Implemented: template insertion and the structured instance admin details.

## 5. Data model

`legal_document_versions` (append-only):

| Column | Meaning |
| --- | --- |
| `kind`, `version` | Identity. |
| `title`, `body_html` | The sanitised HTML shown to people. |
| `body_md` | Canonical plain text (hash, search, fallback). |
| `effective_at` | When the version becomes current. |
| `content_hash` | SHA-256 of the exact agreement. |
| `updated_by`, `updated_at`, `published_at` | Provenance. |

`user_consents` (append-only):

| Column | Meaning |
| --- | --- |
| `user_id`, `kind`, `version` | What was accepted. |
| `content_hash` | The exact text accepted. |
| `accepted_at`, `ip_address`, `user_agent` | Evidence. |

`legal_documents` is the legacy one-row-per-kind table. It is kept only so the
migration can copy existing deployments; new code does not read it.

## 6. Out of scope

- Authoring the legal text or giving legal advice.
- Per-organisation documents. Documents are deployment-wide because the
  instance admin is deployment-wide.
- PDFs, e-signatures and per-locale variants. Text is the current format; a
  locale field is a future addition.
- A per-user acceptance export. Aggregate counts are exposed to the admin; a
  compliance export is a future addition.

## 7. Review checklist

- [ ] Server middleware still enforces consent on every human tenant route.
- [ ] Machine credentials are exempt and tested.
- [ ] The gate cannot render the shell before all documents are accepted.
- [ ] Every acceptance records the version and content hash.
- [ ] A new version blocks a signed-in person at the next request.
- [ ] Sign-out and decline are available on the gate.
- [ ] Public legal text is readable without a session.
- [ ] The sign-up page collects per-document acceptance and the post-login gate
      still enforces it.
- [ ] No active content is rendered from document bodies.
