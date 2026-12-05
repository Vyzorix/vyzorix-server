# AGENTS.md — VYZORIX

## Generated hook migration (2026-08-31)
- **The 14 web hooks in `apps/VyzoriX_web/src/hooks/{commands,diagnostics,events,logs,metrics,registration,updates}/`
  now consume the orval-generated react-query hooks (in `src/generated-rq/`) instead of hand-rolled
  `useQuery`/API-client endpoint objects. REST primary; GraphQL fallback preserved via the
  `_graphql-fallback.ts` helpers. Typecheck + vitest green: `cd apps/VyzoriX_web && tsc --noEmit`
  (0 errors) + `npx vitest run` (577 tests.
- **Query hooks that normalize wire→domain must pass the generated hook's `TData` generic**
  (e.g. `useGetUpdatesVersions<VersionListResult>(...)`) and cast the `queryFn` result
  `as unknown as Awaited<ReturnType<typeof getX>>` — the generated hook types queryFn as the wire
  typebut the `TData` generic retypes the returned `UseQueryResult<TData>` for consumers/tests.
- **Root-barrel type imports**: domain types needed by hooks (`LogListResult`, `RegisteredDevice`,
  `VersionListResult`, `UpdateStatusResponse`, etc.) come from `@vyzorix/api-client` root barrel;
  the migrated files import them via `import type { ... } from '@vyzorix/api-client'`.
- **Stats endpoint moved**: `useDashboardStats` imports `useGetDashboardStats` from
  `@/generated-rq/dashboard/dashboard-stats` (NOT `devices/device-management`).
- **Pre-existing env drift (not migration-caused)**: `bun-types` augments `process.off` overloads
  so the websocket test uses a cast
  (`(process as unknown as { off(event, listener: (...args: never[]) => void) }).off(...)`).

## Generated SDK migration (2026-08-23)
- **The hand-rolled REST endpoints in `packages/API_Client/src/vyzorServer/rest/` are DELETED.**
  All user-facing REST now goes through the orval-generated SDK at
  `packages/API_Client/src/generated/` (tags-split, axios via `generated/rest-bridge.ts` →
  `restClient`). Root barrel exports `getAuth()`, `getMfa()`, `getDevices()`, `getCommands()`,
  `getUpdates()`, `getInbox()`, `getOrganizations()`, `getMembers()`, `getInvitations()`,
  `getSettings()`, `getSessions()`, `getAdmin()`, `getApiKeys()`, `getClientCredentials()`,
  `getServiceAccounts()`, `getContactPoints()`, `getAlerts()`, `getDashboard()`,
  `getDiagnostics()`, `getConnections()`, `getTelemetry()`, `getUpdater()`.
- **What remains in `vyzorServer/rest/`**: `_shared/` (restClient transport: circuit breaker,
  HMAC signing, token refresh, idempotency, batching), `_batching/`, `_connectivity/`,
  `health/`, `oauth/` (browser OAuth helpers — no OpenAPI counterpart). Everything else was
  superseded by the generated SDK and removed.
- **CSRF**: the restClient request interceptor lazily fetches `/v1/auth/csrf-token` before any
  mutating request to `/v1/auth/*` when no token is cached (replaces the old per-endpoint
  `ensureCSRFToken()` preflight).
- **Domain layer** (`src/domain/*/`): re-exports the generated wire types PLUS hook-facing
  normalized types (camelCase, `Date` timestamps) where the GraphQL fallbacks/UI need them:
  `LogEntry`/`LogListResult`/`LogStats` (logs), `Command`/`CommandListItem` (commands),
  `UpdateVersion`/`UpdatePush`/`SyncState`/`ChangelogEntry`/`UpdateStatusResponse` (updates),
  `DeviceInspection`/`TimelineResult`/`TimelineEvent` + `getEventCategory`/`timelineEventTypeLabel`
  (diagnostics), `InboxEntry`/`InboxEntriesResult`/`CreateInboxRequest` (registration),
  `CreateApiKeyInput`/`UpdateApiKeyInput` (apikey). Wire-vs-domain normalization lives in the
  web hooks' `_graphql-fallback.ts` files (e.g. `normalizeWireInspection`, `normalizeInboxEntry`,
  `normalizeWireVersionList`).
- **Server-authoritative constants**: alert metrics are `device_offline_count` /
  `device_offline_percent` / `command_failure_rate` (NOT riskScore/thermalTemp); alert states are
  `inactive|pending|firing|no_data|error`; log event types are the 9-value union from
  `internal/domain/logs`; release types are `major|minor|patch`.
- **OpenAPI drift fixed on the server** (annotations now match real routes): inbox is
  `/v1/device/inbox*` (list/entry/ack/resend, create is public POST /v1/device/inbox);
  dashboard-group endpoints are `/v1/dashboard/device/{imei}/{logs,events,metrics,telemetry,commands}`
  + `/v1/dashboard/events/{recent,types/{type},{id}}` + `/v1/dashboard/stats`; user settings
  are `/v1/me/{settings,preferences,invitations,thresholds,notifications*}`; contact-points are
  `/v1/notifications/contact-points*`; api-keys are `/v1/auth/api-keys*`; updater is
  `/v1/{version,changelog,check-update,download-progress,apk/{name},bin/{name}}`;
  diagnostics are `/v1/device/{imei}/{inspect,timeline}`; `DELETE /organizations/{id}` and member
  `suspend`/`reinstate`/`transfer` are now annotated. The `/v1/me/thresholds` +
  `/v1/me/notifications*` routes are newly MOUNTED (handlers existed but were never wired).
- **Codegen pipeline** (run from repo root): `python3 tooling/codegen/build_schemas.py`
  (CUE `tooling/schema/*.cue` → the generated `apps/api/openapi` package; TypeScript
  comes from the spec via orval, NOT from CUE) →
  `swag init -g cmd/api/api_main.go --parseDependency --output apps/api/swag` (cwd: apps/api)
  → `python3 tooling/codegen/build_openapi3.py` → `python3 tooling/codegen/build_zod.py` →
  `npx orval --config orval.config.js`. The i18n dictionaries are the same kind of
  artifact: `node tooling/codegen/build_i18n.mjs` (see `tooling/codegen/I18N.md`).
  **The DTOs are generated — do NOT hand-edit
  `apps/api/openapi/schemas.go`.** Add/change a DTO in `tooling/schema/*.cue` and re-run
  build_schemas.py; handlers reference them as `openapi.X` in `@Success`/`@Param body`
  annotations and need a `var _ openapi.X` compile-time reference when the package doesn't
  otherwise import openapi. Timestamps are int64 Unix millis.
- **Tests**: 584/584 green. MSW handlers mirror the real server wire shapes (snake_case wire
  DTOs where the server DTOs are snake_case, camelCase where they are camelCase — follow the
  Go struct json tags, not intuition). The pre-existing connectivity test mocked
  `/api/v1/health` but the monitor probes `/health` — now aligned.

## Codegen gotchas (learned on the provisioning client, 2026-11-20)
- **Run orval with no `-p` filter.** `--config orval.config.js -p sdk` regenerates the SDK but
  never writes `packages/API_Client/src/generated/schemas/index.ts`; only the full run does.
- **`tooling/codegen/organize_query_hooks.py` is mandatory after every orval run.** orval emits
  `queryClient.invalidateQueries({ queryKey: getXQueryKey() })` for cross-tag invalidation
  without importing the key; the script restores the imports and drops the calls whose key
  needs a path param. Skip it and `tsc` fails with ~20 `Cannot find name 'getGetXQueryKey'`
  errors in tags you did not touch.
- **A handler must return a named struct, never `gin.H` and never a `domain.*` type.** `gin.H`
  becomes `{[key:string]: unknown}` in the SDK. A domain type drags its enums into the shared
  schema barrel, where two domains' `SyncState` collided (TS2308). Both were found this way in
  the provisioning handlers (`ListJobs`, `GetHealth`).
- **`mutationInvalidates` can only name queries whose key function takes no required args.**
  A path-keyed query's `getXQueryKey(id)` cannot be called with `()`.
  `tooling/codegen/check_mutation_invalidation.py` enforces this; invalidate keyed queries by
  predicate at the call site instead.
- **`packages/API_Client` cannot be typechecked standalone** — its tsconfig `baseUrl` trips
  TS5101 under TypeScript 6 before any source error. Typecheck from `apps/VyzoriX_web`.
- **Cross-language enum drift guard pattern** (used for provisioning vocabulary):
  a Go test reads the TS `*-vocabulary.ts` file and compares it to the Go constants, so adding
  a value on one side only fails the build. Same pattern as `theme_test.go` /
  `auth_preferences_drift_test.go`. Note the Go test result is cached — use `-count=1` when
  proving the test has teeth.

## i18n dictionaries are code-generated (2026-12-05)
- **English lives in the code.** `t('key', { defaultValue: 'English' })` is the
  source of truth. `tooling/codegen/build_i18n.mjs` scans the web app and emits
  `apps/VyzoriX_web/src/lib/i18n/locales/` deterministically (sorted keys,
  generated header), like `build_schemas.py` / `swag` / `orval`. Run
  `pnpm codegen:i18n` after adding strings.
- **Drift gate:** `pnpm i18n:check` is in CI's lint job; it fails when a
  generated dictionary differs from a fresh build. It also fails when a used key
  has no `defaultValue` and no English entry. Dynamic template-literal keys
  (containing `${}`) are skipped by design.
- **Existing translations always win.** The generator only seeds a missing
  key with its English text; it never overwrites an existing value, and it keeps
  keys that are no longer referenced (they are reported, not deleted).
- **Bucketing:** `permissions.*` / `tab.*` → `vyzor-permissions-<lang>.ts`;
  `ns: 'updates'` → `vyzor-updates-<lang>.ts`; everything else →
  `vyzor-common-<lang>.ts`. `common` and `permissions` are merged into the
  `common` i18next namespace at runtime.
- **No machine translation in this step.** Non-English files are complete (they
  contain the English seed for untranslated keys), so a translation workflow can
  replace values without touching structure. Details in
  `tooling/codegen/I18N.md`.
- **Languages:** en, fr, es, pt, ar, ru, sw. Arabic is RTL; the provider sets
  `document.documentElement.dir` from the registry. Adding a language also means
  a loader entry (`vyzor-i18n-loader.ts`) and the server allowlist
  (`supportedPreferenceLanguages` in `auth_preferences_schema.go`), which is
  drift-tested against the client registry.

## Client routing: `/` landing, `/login`, `/app/*` (2026-12-05)
- **Public surface:** `/` is the server-rendered landing page
  (`src/routes/index.tsx` + `ui/pages/landing/landing-page.tsx`) and `/login` is the
  sign-in page. **Every console route lives under `/app/*`** in
  `src/routes/app/`; the console root is `/app`.
- **`Shell` in `__root.tsx`** renders public routes on the server (crawlers get
  the landing copy), redirects unauthenticated `/app/*` visits to `/login`, and
  sends a signed-in visitor on `/login` to `/app/devices`. The boot animation is
  skipped on public pages.
- **`nav-model.ts` treats `/app` as the console root:** `isNavItemActive`
  matches it exactly (not as a prefix of every console path) and
  `humanisePath('/app')` is `Home`.
- **Do not blanket-prefix paths.** UI links are `/app/devices`,
  `/app/alerts`, …; API and query-key paths stay unprefixed (`/organizations`,
  `/alerts`, `/devices/:imei`). A global `/app` rewrite once broke
  `use-leave-organization`, `use-preferences` and the mutation-invalidation
  cache keys — check `src/hooks/**`, `src/lib/query/**` and tests for
  API/query paths before rewriting.
- **SEO:** the root route `head` supplies default title/description/OG; the
  landing route overrides title, description, canonical, Open Graph, Twitter
  Card and `SoftwareApplication` JSON-LD. `SITE_URL` in `routes/index.tsx` is
  the single domain constant to swap at launch. `public/robots.txt` allows `/`
  and `/login` and blocks `/app`; `public/sitemap.xml` lists `/`.
  `public/brand/og-image.png` is the 1200×630 social card.
- **Route tree:** after adding/moving route files, regenerate
  `src/routeTree.gen.ts` with the TanStack generator (the vite plugin does it on
  dev/build; a scripted run is in the session notes).
- **Brand kit:** `marketing/` holds the umbrella README, the GitHub Pages
  placeholder, the ecosystem snippet, the launch article and release notes.
  The `Vyzorix` org is live: hub `Vyzorix/vyzorix`, server
  `Vyzorix/vyzorix-server`, Pages `https://vyzorix.github.io/`. The
  `vyzorix.com` domain and release checksums are still placeholders.

## GraphQL schema generation (2026-08-24)
- The GraphQL schema is **code-first** (`graphql-go`); there is no `.graphqls` SDL file.
  The canonical generated artifact is `apps/api/swag/graphql/schema.graphql` (SDL), produced by
  `cd apps/api && go run ./cmd/graphql-schema -out swag/graphql`.
- The generator renders SDL directly from the built type system with a **nil resolver**
  (BuildSchema only reads field/type defs). graphql-go's executor does NOT execute the standard
  introspection `__schema` query and has no SDL printer — that's why the tool walks
  `Schema.TypeMap()` instead. Output is deterministic (types/fields/args/enums sorted).
- **Drift gate** (same contract as swagger): pre-commit (`tooling/hooks/pre-commit`) and Server
  Gate CI (`.github/workflows/server-gate.yml` step "GraphQL schema drift") both regenerate to a
  temp dir and fail if `swag/graphql/schema.graphql` is stale.
- **Annotating** = editing `Description:` strings on objects/fields/enums in
  `internal/api/graphql/schema/*.go`; they flow into SDL as `"""..."""` doc comments. All 112
  types are documented.

## GraphQL client codegen (2026-08-24)
- `packages/API_Client/src/generated/graphql/` is graphql-codegen output from
  `apps/api/swag/graphql/schema.graphql` (config: `codegen.graphql.ts`, preset `client`).
  It emits typed `XDocument` (TypedDocumentNode) + `XQuery`/`XMutation`/`XQueryVariables` per
  operation. Run: `pnpm exec graphql-codegen --config codegen.graphql.ts` from repo root.
- The generated documents execute through the **existing Apollo `graphqlClient`** via
  `src/generated/graphql/executor.ts` (`gqlQuery`/`gqlMutate`/`gqlExecute`) — HMAC signing,
  org-scoped `/:org/graphql` path, and batching all come from that transport. No new client.
- The hand-rolled `vyzorServer/graphql/{device,settings,updates,diagnostics,logs,commands,
  registration,invitation,membership,organization,realtime}` modules are deleted. The web
  hooks' `_graphql-fallback.ts` import the generated documents from
  `@vyzorix/api-client/generated-graphql` and normalize wire → domain types locally.
- Codegen validation surfaced real drift that was fixed: `organizationId` args were `ID!` in
  some server fields but `String!` in others (unified to `String!`); `AckResult`/`DeregisterResult`
  had no `success`/`error` fields; `ClientSettings` didn't have `theme`/`language`/`timezone`;
  `RegistrationLog`/`DiagnosticLog` types existed in the server schema but were never referenced
  by any field (dead) so the client fragments on them were dropped; the `Subscription` root type
  was defined but never wired into `BuildSchema` (now wired — subscriptions are in the SDL).

## Spec realignment (documents/)
- The `documents/*.md` front-end specs predate the **organization model**. When updating one,
  pull correct context from BOTH the server spec (`documents/SERVER_BACKEND_*_API.md`) AND the
  implemented API Client (`packages/API_Client/`) — the API client is the source of truth for the
  API contract. Key org model facts: every call is org-scoped via `X-Organization-ID` header
  (REST) / `organizationId` GraphQL variable, sourced from `useCurrentOrganizationId()`
  (`apps/VyzoriX_web/src/hooks/_shared/use-current-context.ts`).
- `DEVICE_REGISTRATION_SYSTEM.md` was realigned to v2.0 on 2026-08-15. Notable deltas from v1.x:
  inbox entry paths are `/v1/inbox/:imei` (not `/v1/device/inbox/:imei`); confirm takes
  `commandSecret` (not `confirmed:true`); `resendInboxApproval` endpoint added; domain types
  gained `deviceClass`/`firebaseInstallId`/`operatorId` and dropped `firmware`/`securityPatch`/
  `buildId`/`receivedAt`/`updatedAt`; REST is primary, GraphQL partial; 6-state inbox model
  (pending/acknowledged/approving/approved/rejected/expired) vs the server spec's 3-state model.
- **What is DONE vs TODO for device registration:** the **API Client** package
  (`packages/API_Client/src/domain/registration/` + `vyzorServer/rest/registration/` +
  `vyzorServer/graphql/registration/`) is done & committed. The **web hooks**
  (`apps/VyzoriX_web/src/hooks/registration/use-*.ts`) are DONE (12 files, one per hook) with a
  `_graphql-fallback.ts` helper; data layer is REST-primary with GraphQL fallback for
  inbox/entry/ack/deregister. Tests in `src/test/hooks/use-registration.test.ts` (23 tests). The
  device page UI (`ui/pages/device/`) is the only remaining TODO.
- The server spec (`SERVER_BACKEND_DEVICE_REGISTRATION_API.md`) still uses a simpler 3-state
  model and lacks org scoping in places — treat the API Client domain as authoritative for state.
- `DASHBOARD_COMMANDS_LOGS.md` was realigned to v2.0 on 2026-08-15 (org model). Notable deltas:
  every request is org-scoped via `X-Organization-ID` (REST primary; GraphQL partial fallback for
  commands/logs queries only — command mutations currently OMIT `organizationId`, a gap to fix);
  org scoping is **device-anchored** (only `devices` has `organization_id`; `commands`/`device_logs`
  inherit via `FindByIDAndOrganization`); no GraphQL modules for metrics/telemetry/dashboard
  (REST-only); web UI pages/routes are empty scaffolds (TODO) — the API Client domain + REST data
  layers are DONE. A known server bug: `dashboard_stats` pending-command count + log registration
  counts are global, not org-filtered. New §23 maps 4 new Zustand stores needed
  (`command-queue-store`, `log-stream-store`, `metrics-realtime-store`, `dashboard-store`) plus the
  query-key org-isolation fix (`dashboardStats`/`deviceMetrics`/`latestTelemetry`/`telemetryStats`
  keys currently omit `organizationId`).

## Users & access: invite-only, org-scoped (2026-11-19)

- **Membership is invitation-only.** Nobody joins an organisation except through
  `AcceptInvitation` (token + expiry + email match). Account creation still exists
  (public `POST /v1/auth/register` and GitHub OAuth `FindOrCreateGitHubUser`), but
  an account is not a member. Do not describe this as "no account creation".
- **Removed from the API, permanently:** `POST /auth/admin/users` (direct account
  creation — it skipped `ValidatePassword` and the breach check while the console
  claimed otherwise), `PATCH /auth/admin/users/:id` (rewrote a login address with
  no re-verification, silently ignored `role`), `POST /auth/admin/users/:id/password`
  (silent lateral movement), `GET /auth/admin/users/:id/organizations`.
  `AuthService.CreateUser` is KEPT — boot provisioning calls it
  (`cmd/api/provisioning_adapter.go`). `api/user_routes_contract_test.go` fails if
  any removed route comes back.
- **`GET /auth/admin/users` is org-scoped.** It joins `organization_members` for
  the caller's org (`UserRepository.ListByOrganization`), so an org super_admin can
  never enumerate another tenant's accounts. It returns `OrgUser`
  (membership facts: `member_id`, `role`, `status`, `joined_at`; account facts:
  name/email/avatar/`last_seen_at`). `?status=active|suspended` filters; empty
  means every state except removed.
- **`GET /auth/admin/users/stats`** returns `by_role` counts + `pending_invites`
  for the org. Counting is server-side; never tally the client's pages.
- **Account state is instance authority.** Disable/enable/delete moved to
  `/v1/instance/users/{id}[/disable|/enable]`, guarded by the new
  `admin.users` action on the instance store (granted to `instance_admin`). The
  org-local siblings are `members.write` (suspend/reinstate a membership) and
  `members.delete` (remove a membership) — a different action, not a duplicate.
- **`POST /v1/invitations` is guarded** by `OrganizationContext` +
  `OrganizationMembership` + `requireScope(members.write, org:*)`. The body's
  `organizationId` is optional and rejected when it disagrees with the resolved
  org, so the guard and the write target cannot diverge.
- **`suspended` is storable.** Migration 099 rebuilds `organization_members` with
  `CHECK (status IN ('active','suspended','removed'))` and adds `suspended_at`;
  `MemberStorage.Update` persists it. Before this, suspending a member 500'd on
  the old two-value CHECK.
- **Client gating goes through `useCapabilities()`**
  (`apps/VyzoriX_web/src/hooks/_shared/use-capabilities.ts`): `can(action)` reads
  `GET /me/capabilities`, never a role name. `canManageMember(targetRole)` adds the
  server's rule `actor.Level() > target.Level()`, so a peer admin never sees a
  Suspend button the server would refuse. Note the capability string is
  `action:scope` and the scope itself contains colons — split on the FIRST colon.
- **The admin per-user session endpoints remain** (`GET|DELETE
  /auth/admin/users/:id/sessions`), super-admin gated and audited, but the console
  does not surface them: a user's own sessions live on `/profile?tab=security`.
  Use them for forensics on a compromised account.

## Phase 5 — WebAuthn/passkeys for step-up (2026-12-02)

- **Schema lives with MFA.** The passkey tables (`webauthn_credentials`,
  `webauthn_sessions`) are steps of `groupMFA` in
  `internal/infrastructure/storage/migrations/mfa.go`; there is no separate
  `groupWebAuthn`. The step IDs stay `create_webauthn_credentials` /
  `create_webauthn_sessions` so databases that already ran them do not re-run.
- **Server-side factor selection** (`AuthService.RequestStepUp` in
  `application/auth/auth_step_up.go`):
  - A registered passkey → `webauthn` is the first method on **every** platform,
    not only Android: desktop browsers use Touch ID, Windows Hello or screen
    lock through the same platform authenticator.
  - Email is the fallback when there is no passkey, or when the account has no
    authenticator if the passkey prompt is cancelled.
  - No passkey and no MFA → `email` + `mfa_enroll`; an email failure is fatal and
    returns `ErrStepUpUnavailable`, mapped to 503 `STEP_UP_UNAVAILABLE`. With a
    passkey, an email failure only drops the email option; the passkey still
    works.
  - `hasWebAuthnCredential` is the only gate; the user agent is no longer used
    to decide whether a passkey is offered.
- **Client** (`ui/components/shared/step-up-modal.tsx`): `webauthn` in
  `methods` auto-triggers `stepUpWithPasskey` on mount; cancelling the prompt is
  not an error and falls back to the emailed code or the authenticator. When
  both `email` and `totp` are offered it shows an explicit "Email me a code" /
  "Use authenticator app" choice. If the browser cannot use WebAuthn the modal
  says so and shows the enrollment/fallback path instead of a dead code field.
  The 428 → modal → retry loop is unchanged.
- **Passkey management** (`ui/pages/profile/passkey-section.tsx`, mounted in
  the Security tab): list, add and remove passkeys through
  `/auth/webauthn/credentials` and `/auth/webauthn/register/{begin,finish}`.
  The section hides itself when `isWebAuthnSupported()` is false.
- **Generated contract, not hand-written paths.** The WebAuthn DTOs live in
  `tooling/schema/webauthn.cue`; the handlers are annotated with
  `@Tags webauthn`. The generated SDK is `generated/webauthn/webauthn.ts`
  (barrel `getWebauthn`) and the hooks are
  `generated-rq/webauthn/webauthn.ts`. `use-webauthn.ts` consumes those
  functions, so there are no raw URLs in the hook. `public_key` is `_` in CUE
  (`unknown` in TS) on purpose: the DOM `PublicKeyCredential*Options` types are
  the source of truth for that blob.
- **Codegen pipeline used** (swag v1.16.6 installed at `/workspace/go/bin/swag`):
  `python3 tooling/codegen/build_schemas.py` →
  `cd apps/api && swag init -g cmd/api/api_main.go --parseDependency --output ./swag`
  → `python3 tooling/codegen/build_openapi3.py` →
  `python3 tooling/codegen/build_zod.py` →
  `./node_modules/.bin/orval --config orval.config.js` →
  `python3 tooling/codegen/organize_query_hooks.py`.

## Security activity page (2026-12-02)

- The timeline moved out of the Security tab into its own route:
  `/profile/security/activity` (`routes/profile/security/activity.tsx` →
  `ui/pages/profile/security-activity-page.tsx`). The page renders
  `SecurityActivitySection` with `limit={50}` and `showHeading={false}`.
- The Security tab now has a **Security activity** group with a
  "Recent security activity" row and a **View activity** button. The inline
  section is gone; `SecurityActivitySection` still defaults to 15 entries and a
  heading for other callers.

## Client cache invalidation (2026-12-02)

- **The gap:** orval's `mutationInvalidates` can only name query keys whose key
  function takes no required arguments. Every entity detail query
  (`/organizations/:id`, `/devices/:imei`, `/auth/api-keys/:id`,
  `/service-accounts/:id`, …) therefore stayed stale after a mutation. With the
  global `staleTime: 30_000` and `refetchOnWindowFocus: false`, pausing an
  organisation only changed the UI after a reload.
- **The fix:** `providers/cache-invalidation-provider.tsx` registers a handler
  with the REST transport. Every successful POST/PUT/PATCH/DELETE reports
  `{ method, url }`; `lib/query/mutation-invalidation.ts` invalidates every
  cached query that could contain the affected data:
  1. URL prefixes in either direction (`/organizations` list,
     `/organizations/:id` detail, the mutation path itself).
  2. Hand-written resource keys (`['auth','devices']`, `['members']`) matched
     by alphabetic token against the mutation path segments. ID-like tokens
     (`org-1`, `imei-1`, UUIDs) are ignored so a sibling resource does not
     match just because it carries the same id.
  3. Related auth queries (`/auth/me`, `/me/capabilities`,
     `/auth/organizations`) for `organizations`, `members`, `auth`, `me`,
     `admin` and `instance` mutations. Instance-authority writes
     (`/instance/users/:id/disable`) also refresh the admin account family
     (`/auth/admin/users`, `/auth/admin/users/:id`, `/instance/admins`).
  `/auth/refresh`, `/auth/csrf-token` and `/auth/logout` are ignored (logout clears the cache itself).
- **Org hooks seed instantly:** `useOrganizations` writes the mutation's
  `Organization` into the detail cache with `setQueryData` before invalidating,
  so the Paused tag and the Resume/Pause control flip on the same tick. The
  same wrapper covers update and delete. Both the list and the detail queries
  use `staleTime: 0`, so a reload or a navigation re-reads the lifecycle instead
  of trusting a hydrated snapshot.
- **GraphQL fallbacks are not covered.** `gqlMutate` does not pass through the
  REST transport; their hooks keep their own targeted invalidations.

## Instance axis vs organisation gate (2026-12-02)

- **`OrganisationGate` now returns children immediately for two surfaces:**
  - **Instance surfaces:** `/admin/instance-admins` and `/admin/authentication`.
    Deployment authority is a separate axis: no organisation is required, and
    an organisation's MFA/paused policy must not close these routes.
  - **Account surfaces:** `/profile`, `/notifications`, `/api-keys`,
    `/organizations`. A user with no organisation can still open their account.
  - Org-scoped `/admin/*` pages stay gated (`/admin/users`,
    `/admin/service-accounts`, `/admin/default-preferences`,
    `/admin/provisioning`): their APIs are org-scoped and the server refuses
    them while the organisation requires MFA.
- **Create-organisation flash fixed.** The gate renders `CreateOrganizationPage`
  only when the list is present and empty; `!data` is a loading surface. The
  create hook seeds the list under both the current key and
  `[newOrgId, '/organizations']`, so the post-create navigation cannot read the
  old empty snapshot and show the create page a second time.
- **Selection refreshes identity.** `useSelectOrganization` re-reads `/auth/me`
  after selecting, so `user.organizations` (and therefore role-dependent UI) is
  populated without a reload.
- **`org_role` in capabilities.** `#CapabilitiesResult` now carries `org_role`
  (server resolves the active membership). `useCapabilities().myRole` prefers it
  over the auth-store snapshot. This is what makes the organisation danger zone
  appear for a real `super_admin` when the login payload had no organisation
  list or the store is stale.

## Device console contract (2026-12-03)

- `documents/DEVICE_CONSOLE_CONTRACT.md` is the requirements map and contract targets
  for `/devices`, `/devices/$imei`, and the device-scoped surfaces that hang off it:
  terminal, telemetry, apps, alerts and logs. It is a specification to delete once
  built.
- The device detail route is the hub: the other pages consume the selected device
  (`?imei=`), its permission checks and the shared realtime invalidation.
- Server extensions listed in the contract: `GET /v1/devices` filters/tags,
  `GET /v1/devices/:imei/overview`, `POST /v1/devices/commands` (bulk),
  `GET /v1/dashboard/device/:imei/recordings` (list), `GET /v1/deploy/:imei/apps`,
  `GET /v1/deploy/catalog`, `GET /v1/alerts/instances`, annotate
  `GET /v1/alerts/history`, `GET /v1/telemetry/estate`, and letting the PTY critical
  tier accept a fresh passkey/TOTP step-up proof.
- `prd-profile-security.md` was deleted. Its last code reference (a comment in
  `user_storage.go`) was removed; do not recreate the PRD.

## Device telemetry v2 and diagnostics (2026-12-03)

- **Android collector.** `cloud-connector/.../telemetry/DeviceMetricsCollector.kt`
  reads CPU (`/proc/stat` delta + `/proc/loadavg`), memory (`ActivityManager` +
  `/proc/meminfo` swap), app/native heap (`Runtime` + `Debug`), battery
  (`BatteryManager`), network (`TrafficStats` + `NetworkCapabilities` +
  `WifiInfo` link speed, guarded against missing `ACCESS_WIFI_STATE`) and
  container network (`/proc/net/dev` non-loopback aggregate). GPU is best-effort
  (`/sys/class/kgsl/kgsl-3d0/gpubusy`) and reports `gpuAvailable=false` when the
  platform has no unprivileged counter. `ProcMetricsParsers.kt` is the pure,
  unit-tested half.
- **Frame v2.** `TelemetryFrame`/`TelemetryReporter.Sample` carry the new fields;
  `DeviceTelemetrySource` wires the collector in. Zero/absent means "not
  reported", never a fabricated value.
- **Server risk is server-owned.** `domain/telemetry/risk.go` computes
  `riskScore`/`riskTier` from the reported facts; `ws_client.processTelemetry`
  overwrites whatever the device sent. Thresholds: CPU 70/90, memory 75/90,
  app heap 80/95, battery temp 40/45, battery level 20/10 (inverted), network
  utilisation 70/90, container faults 1/10.
- **Storage.** `telemetry` gained `cpu_percent`, `memory_percent`,
  `app_heap_percent`, `battery_level`, `battery_temp_c`, `network_rx_bps`,
  `network_tx_bps`, `network_utilization_percent`, `container_rx_bps`,
  `container_tx_bps`, `risk_tier` via `migrateTelemetryMetricsV2` in
  `groupTelemetry`. Save/List/ListSince and the metrics repository read them.
- **APIs.** `TelemetryEntry`, `TelemetryHistoryEntry`, `TelemetryFrameDTO`,
  `TelemetryStatsDTO`, `TelemetryStatsResult` carry the fields; latest/history/
  stats/export map them. The history `Query` response and its CSV export carry the
  v2 columns too. `DeviceInspectionResult` gained `performance` and
  `recommendations`; the diagnostics service parses the latest stored frame for
  the metrics and reads `riskScore`/`riskTier` back from the stored row (risk is
  computed on ingest, so it is not in the raw frame the device sent), then emits
  actionable guidance with Android CLI actions.
- **Alerts.** New metrics: `device_cpu_percent`, `device_memory_percent`,
  `device_app_heap_percent`, `device_battery_percent`, `device_battery_temp`,
  `device_network_utilization_percent`, `device_network_rx_kbps`,
  `device_network_tx_kbps`, `device_container_rx_kbps`,
  `device_container_tx_kbps`, `device_risk_score`. `MetricSource` emits a
  per-device series (`device_id` + `device_class`) plus an estate aggregate
  (max/min/sum as documented).
- **Emulator verification.** Six `TelemetryInstrumentedTest` cases passed on
  `lab33(AVD) - 13` (CPU/memory, battery/network, wire frame v2). The live
  `CloudEnrollmentE2ETest` enrolled a device, held the signed socket and sent a
  v2 frame; the server stored `cpu=42.5, memory=61, heap=25, battery=88,
  batteryTemp=31.5, rx=1024, tx=512, util=12.5, container=2048/1024`
  with `risk_tier=low`.
- **Live server checks (2026-12-03).** Against `.local-dev` on `:3000`: a
  deliberately bad frame over the device WS was stored with
  `risk_score=100, risk_tier=critical` (server-owned); `/v1/telemetry/latest`,
  `/stats`, and `/history` returned the v2 fields; `/v1/device/:imei/inspect`
  returned `performance` (riskTier critical) plus nine actionable
  recommendations (`cpu_high`, `memory_high`, `app_heap_high`, `thermal_high`,
  `battery_low`, `network_high`, `container_network_errors`, `gpu_unavailable`,
  `risk_high`); an alert rule on `device_cpu_percent` (gt 90) fired on both the
  per-device series and the estate aggregate.
- **CUE/codegen** was rerun for the telemetry/diagnostics DTOs.

## Device telemetry v2.1 — the 17 extra stats (2026-12-03)

- **Fields.** The frame gained 49 scalar fields plus 6 lists:
  - thermal: `thermalStatus`, `thermalHeadroom`, `thermalZones[]` (+ `thermalZonesAvailable`)
  - CPU: `cpuCorePercent[]`, `cpuFreqKHz[]` (+ `cpuFreqAvailable`)
  - storage: `storageDataFreeBytes/TotalBytes`, `storageEmulatedFreeBytes/TotalBytes`
  - power: `powerSaveMode`, `deviceIdleMode`, `interactive`
  - display: `displayWidthPx/HeightPx/DensityDpi/RefreshRateHz`
  - posture: `lowRamDevice`, `deviceLocked`, `rootDetected`, `selinuxEnforcing`, `emulator`
  - battery detail: `batteryPlugged`, `batteryTechnology`, `batteryChargeCounterUah`,
    `batteryEnergyCounterNwh`
  - memory detail: `memoryCachedBytes/BuffersBytes/SlabBytes/DirtyBytes/WritebackBytes`
  - app health: `gcCount`, `gcTimeMs`, `pssBytes`, `rssBytes`, `threadCount`
  - own-process I/O: `processReadBytes`, `processWriteBytes`
  - network detail: `networkMetered`, `wifiRssiDbm`, `wifiFrequencyMhz`, `networkInterfaces[]`
  - privacy-gated: `appStorage[]`, `uidNetworkRx/TxBytes`, `installedApps[]`/`installedAppCount`,
    `wifiSsid`, `wifiBssid`, `ipAddresses`, `dnsServers` + availability flags.
- **Privacy gate.** `TelemetryPolicy` (`cloud-connector/.../telemetry/TelemetryPolicy.kt`)
  reads four booleans from SharedPreferences `vyzorix.telemetry`
  (`perAppStorage`, `perUidNetwork`, `installedApps`, `networkIdentity`); all default
  **false**. Per-app storage and per-UID network also require the `PACKAGE_USAGE_STATS`
  app-op (declared in both manifests, `tools:ignore="ProtectedPermissions"`).
  `TelemetryPolicy.allEnabled()` is for tests.
- **Server storage.** The 49 scalars are columns added by the **new** step
  `add_telemetry_metrics_v21` in `groupTelemetry` — do NOT append columns to
  `add_telemetry_metrics_v2`, which is already recorded in existing databases and
  would never re-run. Lists stay in `frame_data` (raw payload); `TelemetryEntry`
  carries the scalars only.
- **Risk.** `ComputeRisk` also scores thermal status (2=50, 3=75, 4=90, 5/6=100),
  thermal headroom (0.9 warn / 1.0 critical) and data-partition free % (10 warn /
  5 critical, inverted).
- **Alerts.** New metrics: `device_thermal_status`, `device_thermal_headroom`,
  `device_storage_free_percent`, `device_storage_emulated_free_percent`,
  `device_gc_time_ms`, `device_pss_bytes`, `device_thread_count`,
  `device_wifi_rssi_dbm`. Lower-is-worse metrics aggregate with **min**; byte
  rates sum; the rest max.
- **Diagnostics.** `/v1/device/:imei/inspect` `performance` now carries all 49
  scalars plus the lists (`thermalZones`, `networkInterfaces`, `appStorage`,
  `installedApps`). New recommendations: `storage_low`, `thermal_throttled`,
  `thermal_headroom`, `power_save_mode`, `thread_count_high`, `wifi_weak`,
  `low_ram`, `root_detected`, `emulator`.
- **What stock Android actually allows (measured on lab33 / Android 13, app UID).**
  Allowed: `/proc/meminfo`, `/proc/self/status`, `/proc/self/io`,
  `/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq`, `PowerManager` thermal
  APIs, `StatFs`, `BatteryManager`, `TrafficStats`, `ConnectivityManager`,
  `StorageStatsManager` (with usage access). **Denied**: `/proc/stat`,
  `/proc/loadavg`, `/proc/net/dev`, `/sys/class/thermal/*`,
  `/sys/fs/selinux/enforce`, `/sys/class/kgsl/*` — and `targetSdk` 26/28 does not
  change that. So on modern stock Android CPU %, load, per-core CPU, container
  network, thermal zones and the SELinux flag read as 0/false/unavailable without
  root; the collector degrades rather than fabricating. GPU remains root-only.
- **Tests.** 7 `TelemetryInstrumentedTest` cases (including the v2.1 collector)
  and `CloudEnrollmentE2ETest` pass on `lab33(AVD) - 13`. A live v2.1 frame over
  the device WS stored `risk_score=100/risk_tier=critical`; latest/history/inspect
  returned the fields; a `device_storage_free_percent < 10` rule fired on both
  the per-device series and the estate aggregate.
- **Unrelated build fixes required for `:android-core:compileDebugKotlin`:** a
  nested `/*` inside a KDoc in `AdbShellInstaller.kt` and `Sequence.takeLast`
  (which does not exist) in `AdbShellProvisioner.kt` were repaired.

- **Dashboard telemetry path.** The legacy `/v1/dashboard/device/:imei/telemetry`
  (`metrics.GetTelemetryResponse`) was extended too: `domain/metrics.TelemetryFrame`,
  `MetricsRepository.GetTelemetryFrames`/`GetLatestTelemetry`, `TelemetryFrameDTO`
  and `TelemetryStatsDTO` all carry the v2.1 fields, and `GetTelemetry` maps them.
  The metrics block's `dashboard.Use(... ScopeOrg)` was wrong for
  `devices.telemetry.read` and leaked into the telemetry route; it now uses
  `ScopeTelemetry`, so `/v1/dashboard/device/:imei/{telemetry,metrics}` return 200;
  `dashboardStatsHandler` was likewise moved to `devices.read`/`ScopeDevices`.
  `writeCSV` now writes all 57 columns (legacy 5 + 48 v2.1 scalars + 4 flags).
- **Availability flags (explicit).** The frame and every telemetry response now
  carry `cpuAvailable`, `loadAvailable`, `containerNetworkAvailable`,
  `selinuxAvailable` (snake_case in `TelemetryEntry`). They are **non-optional in
  responses** (no `omitempty`) so a blocked read is `false`, not absent. Inspect
  emits `cpu_unavailable` / `container_network_unavailable` info when blocked.
- **`network_drops`** is emitted from the per-interface `rxDropped`/`txDropped`
  sum (action `net ifaces`/`net`); `container_network_errors` still covers the
  container's own errors/drops.

## Device console follow-ups: location, deletes, HMAC, retention (2026-12-03)

- **Precise location.** Android `DeviceMetricsCollector.readLocation()` reads the last
  known fix from `LocationManager` (GPS, network, passive) behind
  `TelemetryPolicy.deviceLocation` (default **true**; runtime location permission is
  checked). Frame fields: `latitude`, `longitude`, `locationAccuracyM`,
  `locationProvider`, `locationAt`, `locationAvailable`. New migration step
  `add_telemetry_location`; latest/history/inspect/`DevicePerformanceInfo` carry them.
  The overview `DeviceLocationCard` shows coordinates, accuracy, provider, fix time and
  an OpenStreetMap link, or an "unavailable" hint. The old manual `location` settings
  field is no longer edited in the UI (it remains in the schema for compatibility).
- **Per-device deletes.** `DELETE /v1/dashboard/device/:imei/logs` (`devices.write`) and
  `DELETE /v1/telemetry/device/:deviceId` (`devices.telemetry.write`). Logs tab
  "Clear logs", telemetry "Clear history", metrics "Clear metrics" (metrics are derived
  from telemetry, so the same endpoint clears them). Each is confirm-gated and uses
  `PermissionAction`.
- **HMAC policy.** `device_settings.enforce_hmac` (migration step
  `add_device_settings_enforce_hmac`), exposed as `enforceHmac` on the settings DTO and a
  Settings → Security toggle. Enforcement is in `ExecuteHandler.signingPolicyAllows`: when
  the flag is on and the device has no registered public key, a command is rejected with
  400 "this device requires signed commands but has no registered signing key". The server
  always signs frames with its keypair path; this flag governs whether an unverifiable
  device may receive commands at all.
- **Deregistered devices.** `GET /v1/deregistered-devices` and
  `POST /v1/deregistered-devices/:imei/restore` (separate prefix so the static path does
  not collide with `/devices/:imei`). Permanent delete reuses
  `DELETE /v1/devices/:imei?hard=true`. The UI page is `/devices/deregistered` (linked
  from the Devices page), with Restore and Delete permanently. Console queries exclude
  `deregistered_at IS NOT NULL`; this page is the only surface that lists retained rows.
- **Permission gating.** Every new device action is wrapped in `PermissionAction`
  (`devices.read` for the retention link, `devices.write` for restore/HMAC toggle,
  `devices.delete` for permanent delete, `devices.telemetry.write` for clears).

- **Location refinement.** The Android collector prefers `NETWORK`/`PASSIVE` fixes
  before `GPS` and reverse-geocodes with `Geocoder` into `locationCountry` /
  `locationArea` (migration `add_telemetry_location_area`). The overview card shows
  country, area, coordinates, accuracy, provider and fix time; if no fix was reported
  it renders the "unavailable" hint rather than a fabricated location.
- **Owner on the overview.** `DeviceDetailResponse` gained `ownerName` / `ownerEmail`
  (resolved from `users` via `userRepo.FindByID`); `DeviceIdentityCard` shows them.
- **Danger zone state.** The settings Disconnect row is state-aware: connected →
  "Disconnect" (enabled), disconnected → "Disconnected" (disabled), with a matching
  description.
- **Device avatar.** `ui/components/device/device-avatar.tsx` renders a deterministic
  HSL-coloured 40px rounded-square device glyph (larger than user avatars) in the
  device list row, derived from the device id.

## Repository layout
- `apps/api/` — Go server (go.mod). Does NOT consume the TS SDK.
- `apps/VyzoriX_web/` — Vite + TanStack Start web app. Consumes `@vyzorix/api-client` (workspace symlink) for connectivity only.
- `packages/API_Client/` — `@vyzorix/api-client` TS SDK (source-only, consumed via workspace, no published build).
- `packages/ui/` — `@vyzorix/ui` theme system (Emotion) and shared components.
- `tooling/` — repo scripts and shared config: `tooling/vite/config.mjs` (vite helper) and `tooling/eslint/architecture.mjs` (the `vyzo` layered-architecture ESLint plugin).

## API_Client (`packages/API_Client`) conventions
- **TypeScript**: `npx tsc --noEmit --ignoreDeprecations 6.0` (baseUrl is deprecated in TS 7.0; the `--ignoreDeprecations 6.0` flag is REQUIRED or tsc errors). Internal path alias `@/*` → `./src/*` (defined in the package's own tsconfig, NOT in the web app's tsconfig). **Both `tsc --noEmit --ignoreDeprecations 6.0` and `eslint src` are 0-error green** as of 2026-08-15.
- **Auth REST endpoints split (refactor)**: `packages/API_Client/src/vyzorServer/rest/auth/rest-auth-endpoints.ts` now contains ONLY auth-core: `fetchCSRFToken`, `login`, `loginWithTokens`, `register`, `logout`, `getMe`, `updateName`, `refreshToken`. MFA endpoints moved to `rest/mfa/mfa-endpoints.ts`; password-reset to `rest/password/password-endpoints.ts`; email verification to `rest/email/verification-endpoints.ts`. All three are re-exported via `export * from "./mfa|password|email"` in `rest/index.ts`, so the root `@vyzorix/api-client` barrel still exports `getMFAStatus`/`enrollMFA`/`verifyMFA`/`forgotPassword`/`resetPassword`/`verifyEmail`/etc. as before — consumers see no break. `login`/`loginWithTokens` return discriminated unions (`LoginResult`/`LoginWithTokensResult`); see the web-app hooks-layer note for the narrowing pattern tests must use.
- **Entry points (web/node separation)**:
  - `@vyzorix/api-client` (root, `src/index.ts`) — universal/browser-safe surface: domain types/mappers/validators, config, REST client (axios), connectivity, batching, GraphQL. Deliberately does NOT export `crypto`/`security`/`websocket`/`device` so `node:crypto`/`Buffer` never enter a browser bundle.
  - `@vyzorix/api-client/node` (`src/node.ts`) — Node-only: re-exports root + `crypto` (node:crypto HMAC/AES-256-GCM/HTTP signing), `security` (SSL pinning via node:crypto/tls), `websocket` (WebSocket client), `device` (device client; signs requests via node:crypto).
  - `package.json` `exports` uses `browser`/`node`/`import`/`default` conditions.
- **Shared domain primitives** live in `src/domain/_shared/` (`DeviceStatus`, `Pagination`, `MetricThreshold`, `RawPagination`, `paginationFromRaw`, `validateIMEI`, `ValidationResult`, ...). Each context entity file re-exports the shared types it needs via `import type` + `export type`. Do NOT duplicate type definitions across contexts.
- **Singleton state**: mutable per-session state is consolidated into single state objects (`clientState` in `rest-client.ts`, `authContextState` in `auth-context.ts`, `graphqlState` in `graphql-client.ts`, `batcherState` in `request-batcher.ts`). `resetClientState()` / `auth.clear()` / `resetBatchers()` reset for tests. Isolated single lazy-singleton instance vars behind `getX()` factories (e.g. `defaultMonitor`, `deviceClient`, `sslPinningInstance`) are the accepted pattern.
- **Naming to avoid context collisions**: `diagnosticTelemetryFromRaw` (not `telemetryFromRaw`), `timelineEventTypeLabel` (not `getEventTypeLabel`), `RawRegisteredDevice` (not `RawDevice`) in registration context.
- **Updates context contract** (`packages/API_Client/src/{domain,vyzorServer}/updates/`): server (Go) field names are authoritative. GraphQL `UpdateVersion` type exposes `releasedAt` (the domain entity keeps `releaseDate` — mappers translate). Push operations use the **version string** (`version`, e.g. `v1.2.0`) — NOT `versionId`/`version_id` (UUID). History entries (`PushHistoryEntry`) return aggregate counts (`deviceCount`/`pending`/`acknowledged`/`failed`), NOT a `devices[]` array; only `updatesHistoryDetail` returns `devices[]`. The `syncUpdates` GraphQL mutation takes NO `$organizationId` arg (server design); it is org-scoped via the endpoint URL `/v1/orgs/:orgId/graphql`. GraphQL fragments MUST be inlined via `${FRAGMENT}` interpolation or Apollo can't resolve `...Fragment` spreads. `graphql/index.ts` re-exports updates via `export * from "./updates"`.
- **Build**: `pnpm build` runs `tsup src/index.ts src/node.ts --format cjs,esm`.
- **React peer**: `peerDependencies.react` is `>=18.2.0` (covers both the RN 18 line and the web app's React 19). Do NOT narrow it back to `^18.2.0` — that excludes the web consumer's React 19 and forces pnpm to install a duplicate react 18 into the SDK context (lockfile drift, see git history).
- **Install**: `pnpm install` at repo root (corepack `packageManager: pnpm@11.5.2`). `pnpm install --frozen-lockfile` is the CI mode and is currently green for the SDK's own peer deps; remaining `pnpm peers check` warnings (eslint/typescript/tsconfck/vite/react-native-reanimated) are pre-existing dev-tooling drift in other packages, not SDK-caused.

## Working in this repo
- pnpm workspace (`pnpm-workspace.yaml`); root `package.json` workspaces `apps/*` + `packages/*`.
- When typechecking the web app, pre-existing `@/domain/...` resolution errors from API_Client source are expected (web tsconfig `@/*` → its own `./src/*`, not API_Client's). These are NOT caused by SDK changes.
- Corepack prompts block `pnpm`: always prefix `COREPACK_ENABLE_DOWNLOAD_PROMPT=0` when invoking pnpm.
- Web app typecheck: `./node_modules/.bin/tsc --noEmit` from `apps/VyzoriX_web` (strict mode, `noUnusedLocals`/`noUnusedParameters`/`noUncheckedIndexedAccess` on). `tsc` is the authoritative check. The webapp's `eslint.config.js` imports the `vyzo` plugin from `tooling/eslint/architecture.mjs` (plain JS, no build step).

## Frontend stores layer (`apps/VyzoriX_web/src/stores/`)
- **Architecture decision (3 conflicts resolved)**:
  1. **Auth single source**: `authContext` (API client singleton) owns tokens/refresh/lockout. `useAuthStore` is a bridge-only — subscribes to `authContext.onChange`, mirrors `AuthState`+`LockoutState`, derives `status` (unauthenticated|mfa_required|needs_organization|authenticated|locked), and holds only the transient `mfaChallenge` (MFA challenge is per-login UI state, not persisted). `authContext` was exported from the browser entry by adding a scoped `export { authContext, ... } from './auth'` to `packages/API_Client/src/vyzorServer/index.ts` (scoped, NOT `export *`, to avoid an `ApiError`/`parseApiError` collision already re-exported via `rest/_shared`).
  2. **Auth presentation hooks** (`apps/VyzoriX_web/src/hooks/auth/`): TanStack Query mutations wrapping the real API client — `useLogin` (`loginWithTokens`; on MFA-required stages `mfaChallenge` instead of authenticating), `useRegister` (no auto-login — server requires email verification first), `useLogout` (clears local state + query cache even if the server call fails), `useMfaVerify` (calls `verifyMFA` then `setFromMfaVerify` which also fetches `/me` to reconcile the full user), `useForgotPassword`/`useResetPassword`/`useResendPasswordReset`, `useAuthCallback` (parses OAuth redirect URL via `oauth.parseCallback`, hydrates via `/me`), `useAuthSession` (activity-timeout auto-logout; token refresh is already scheduled by `authContext`). **`setFromMfaVerify`** was added to `authContext` + `useAuthStore` because the MFA verify response carries tokens + a *partial* user (no orgs/memberships) — the store fetches `/me` after ingesting tokens to derive correct `needs_organization` vs `authenticated` status. **Bug fixed**: `MFAVerifyResponse.user.role` was missing from the domain type + raw mapper (server `auth_mfa.go` sends `"role"`), causing `authContext.setFromMfaVerify` to fail tsc — added `role` to `MFAVerifyResponse` (`domain/auth/auth-entity.ts`), `RawMFAVerifyResponse` + `mfaVerifyResponseFromRaw` (`domain/auth/auth-mappers.ts`), and the MSW handler.
  3. **Connection = three separate things**: `useWebSocketStore` (socket state), `useConnectivityStore` (network online/offline + offline queue), and `useDeviceStatus(deviceId)` hook (per-device server-side online status, TanStack Query, invalidated by WS events). Never merged.
  4. **Server vs client state**: server data (profiles, devices, command status, logs) lives in TanStack Query hooks; client UI state (selected device, theme, pending-command spinners) lives in stores. `useCommandDispatchStore` holds only the optimistic pending list; command STATUS (pending/delivered/completed/failed/cancelled) is server data via `useCommandStatus` query cache.
- **Dashboard WebSocket is GraphQL subscriptions, NOT device HMAC.** Verified in `apps/api/internal/api/server_graphql.go`: the dashboard WS endpoint `GET /:org/graphql/ws` is in the `cookieAuth` middleware group (HttpOnly `vyz_session` cookie, browser sends automatically on upgrade) + org membership check. The `WebSocketClientImpl` (device HMAC via `signWebSocketConnect`/`node:crypto`, `@vyzorix/api-client/node`) is **device-side only** — do NOT use it in the web app. `useWebSocketStore` owns a `graphql-ws` `createClient` instance (lazy=false hot connection, `retryAttempts: Infinity`, `keepAlive: 10s`) at `wss://host/v1/orgs/{org}/graphql/ws`, reading org from `getCurrentOrganizationId()`. `graphql-ws` is a direct dep of the web app (not just the API client). NOTE: the API client's `graphqlClient` (Apollo) is HTTP-only — it has no `WebSocketLink`/subscription transport yet, so subscription GQL documents (`DEVICE_UPDATED_SUBSCRIPTION` etc. in `graphql/realtime/`) can only run via this store's `graphql-ws` client.
- **`ConnectivityMonitor` is a singleton** (`getConnectivityMonitor()`/`initConnectivityMonitor()` from `@vyzorix/api-client`): `getState()`, `subscribe(cb)` (returns unsubscribe, fires immediately), `getQueueSize()`, `getQueuedRequests()`, `flushQueue()`, `clearQueue()`, `checkConnectivity()`. `useConnectivityStore` bridges it once (replaces the per-component `useState`+`useEffect` re-subscribe pattern in the old `hooks/connectivity/use-connectivity.ts`).

## Frontend hooks layer (`apps/VyzoriX_web/src/hooks/`)
- **Server data = TanStack Query v5 (`@tanstack/react-query` ^5.83.0 / installed 5.101.0)**; client/transient state = Zustand stores. Hooks NEVER re-fetch the API client singletons directly for server data — they go through `useQuery`/`useMutation`, which call the API client endpoint objects. The Zustand stores are consumed for: org context (`useCurrentOrganizationId` from `useAuthStore`), selected device (`useSelectedImei` from `useDeviceSelectorStore`), optimistic pending commands (`useCommandDispatchStore`), and the WS socket (`useWebSocketStore`).
- **QueryClient infra**: `src/lib/query-client.ts` (`createQueryClient` factory + `getQueryClient` browser-singleton; `isServer` from `@tanstack/react-query` is a boolean const, NOT a function), `src/lib/query-keys.ts` (key-factory convention: `['devices', imei]`, `['devices', {params}]`, etc.), `src/providers/query-provider.tsx` (`QueryProvider` wrapping `QueryClientProvider`). No app shell exists yet — `QueryProvider` is the seam that will mount under the root.
- **Context helpers** (`src/hooks/_shared/use-current-context.ts`): `useCurrentOrganizationId()` (returns `string|null`), `useRequiredOrganizationId()` (throws if null), `useSelectedImei()` / `useRequiredImei()` (reads `useDeviceSelectorStore.selectedDevice?.imei`). The `null→undefined` coercion (`orgId ?? undefined`) is required because the API client params type org as `string | undefined` while the store holds `string | null`.
- **Server-data hooks by feature** (each file compiles clean under strict `noUnusedLocals`):
  - `auth/use-me.ts`: `useMe`, `useMyOrganizations`, `useMyInvitations`, `useSelectOrganization` (mutation invalidates `me` + removes all org-scoped caches on org switch).
  - `device/use-devices.ts`: `useDevices(params?)`, `useDevice(imei?)`, `useDeviceConnectionStatus`, `useDeviceSettings`, `useUpdateDeviceSettings`, `useDeviceCount`, `useDeviceStats`, `useDeregisterDevice`, `useDisconnectDevice`.
  - `logs/use-logs.ts`: `useDeviceLogs`, `useLog`, `useLogStats` (cursor pagination).
  - `diagnostics/use-diagnostics.ts`: `useDeviceInspection`, `useDeviceTimeline` (inline `TimelineParams`; the API methods are `diagnostics.inspectDevice`/`getTimeline`, NOT `getDeviceInspection`/`getDeviceTimeline`).
  - `events/use-events.ts`: `useDeviceEvents`, `useRecentEvents`, `useEventsByType`, `useEvent` (offset pagination).
  - `metrics/use-metrics.ts`: `useDeviceMetrics`, `useDashboardStats`, `useExportMetrics` (`fetchDeviceMetrics`/`fetchDashboardStats`/`exportMetrics` are named function exports, NOT an object).
  - `telemetry/use-telemetry.ts`: `useTelemetryHistory`, `useLatestTelemetry`, `useTelemetryStats`, `useExportTelemetry` (`queryTelemetryHistory` etc. named fns; `LatestTelemetry`/`TelemetryStats`/`TelemetryHistoryParams`/`TelemetryHistoryResponse` types are defined in the telemetry REST endpoint file, NOT in `domain/telemetry`).
  - `commands/use-commands.ts`: `useCommandHistory`, `useCommand`, `usePendingCommands`, `useSendCommand` (mutation → `commands.send` + optimistic `addPending` to `useCommandDispatchStore`), `usePollCommandStatus` (wraps `pollCommandStatus` from the API client; on terminal status removes pending + invalidates command/pending caches), `useCancelCommand`, `useRetryCommand`.
  - `apikey/use-api-keys.ts`, `session/use-sessions.ts`, `settings/use-settings.ts` (user-level `settings`, NOT org-level — the org-level `settings` in `rest/organization/` is a different object with the same identifier), `registration/use-registration.ts`, `organization/use-organizations.ts`.
- **Multi-client API key system — server contract (authoritative)** (`apps/api/internal/api/handlers/auth/keys_handler.go` + `internal/api/handlers/admin/key_admin_handler.go`):
  - **User endpoints** (`/v1/auth/api-keys`): POST→201 (full key w/ `api_key` shown once + `user_id`), GET list→200 (`{keys, pagination, monthly_limit, keys_created_this_month}` — keys are `APIKeyResponse` WITHOUT `user_id`), GET `/:id`→200 (`APIKeyResponse`, no `user_id`), PATCH→200 (`APIKeyResponse`), DELETE→**204 No Content** (empty body — API client `revoke` returns `void`), POST `/:id/rotate`→**200 OK** (NOT 201 as the design doc says — new full key + `user_id`). `user_id` is ONLY in create/rotate responses; list/get/patch omit it → `RawApiKey.user_id` + `ApiKey.operatorId` are optional (`string | null`/`?:`). All timestamps are RFC3339 ISO **strings** (Go `time.Time` serialization), NOT numbers.
  - **Admin endpoints** (`/v1/admin/api-keys`): GET list→200 (`{keys: []AdminAPIKeyResponse, pagination}` — `AdminAPIKeyResponse` = `APIKeyResponse` + `user_id` + `user_name`, via `ListAllWithUser` which JOINs the `users` table for `name`), GET `/user/:userId`→200 (returns `ListAPIKeysResponse` = `{keys: []APIKeyResponse, pagination, monthly_limit, keys_created_this_month}` — keys WITHOUT `user_id`/`user_name` since identity is in the URL → `AdminKeyInfo.user_id`/`user_name` are optional), DELETE `/:keyId` (force-revoke)→**204 No Content** (`void`), GET `/stats`→200 (`AdminGlobalKeyStats`), GET `/stats/user/:userId`→200 (`AdminUserKeyStats`).
  - **Server fix applied**: added `storage.APIKeyWithOperator` struct (embeds `APIKey` + `OperatorName string`) + `ListAllWithUser` repo method (JOIN `users` on `api_keys.user_id = users.id`, SELECT `users.name`). `domain.AdminAPIKeyResponse` struct (embeds `APIKeyResponse` + `OperatorID` + `OperatorName`). Service `ListAllKeys` now calls `ListAllWithUser` and builds `AdminAPIKeyResponse`. Mock repos in `api_key_service_test.go` + `keys_handler_test.go` implement the new interface method. govet `fieldalignment` satisfied by ordering pointer-sized fields first (strings before embedded struct).
  - **API client types** (`packages/API_Client/src/vyzorServer/rest/admin/admin-endpoints.ts`): `AdminKeyInfo` (user_id/user_name optional, timestamps as `string`), `AdminKeyListResult` (`{keys, pagination:{page,limit,total,total_pages}}`), `AdminGlobalKeyStats`, `AdminUserKeyStats`. All exported via `rest/admin/index.ts` → root `@vyzorix/api-client` barrel.
  - **MSW handlers** (`apps/VyzoriX_web/src/test/msw/vyzor-msw-handlers-apikeys.ts`): user CRUD + rotate, RFC3339 timestamps, 204 on revoke (matches Go contract). Wired into `vyzor-msw-handlers-index.ts`. `resetApiKeyFixtures()` resets module-level state per test.
  - **Tests**: `src/test/hooks/use-api-keys.test.ts` — 12 integration tests (list disabled w/o org, list+map+stats, single get+404, create returns secret, update, revoke 204 + cache removal, rotate new secret, cache-invalidation for create/revoke).
  - **Go tooling**: Go 1.27 not preinstalled in the container — installed to `/tmp/go-install/go` (`export PATH="/tmp/go-install/go/bin:$PATH"`). golangci-lint v2.14.0 (pinned in `apps/api/.golangci-version`) installed via `go install` to `/tmp/gopath/bin`. Run with `CGO_ENABLED=1` (sqlite3 is CGO). `GOPATH=/tmp/gopath GOCACHE=/tmp/gocache GOTOOLCHAIN=local`.
- **Realtime hooks** (`realtime/use-realtime.ts`): `useWebSocketConnection` (lifecycle: connect on org select, disconnect on unmount/org change), `useDeviceUpdates`, `useTelemetryStream`, `useCommandStatusStream`, `useOrganizationEvents`, `useMemberEvents`. All subscribe via `useWebSocketStore.subscribe` with a `graphql-ws` `SubscribePayload` whose `query` field is a **string** (the API client subscription exports are `@apollo/client` `gql` DocumentNodes; their raw body is read via `doc.loc.source.body`). Each `next` handler invalidates the matching TanStack query cache. `$deviceId`/`$dispatchId` are nullable `ID`; `$orgId` is `ID!`.
- **Spec realtime data hooks** (`realtime/use-realtime-data.ts`, spec §8.2–§8.4): three presentation hooks that wrap `useWebSocketStore.subscribe` for transient UI state (NOT React Query cache):
  - `useDeviceTelemetry({ imei })` → `{ telemetry, telemetryHistory, isLoading, error }`. Maintains a 100-frame ring buffer (`telemetryHistory`); each incoming frame is validated via `validateTelemetry` (range checks on `riskScore`/`bufferLevel` 0–100) before it surfaces — invalid frames are silently dropped.
  - `useDashboardEvents({ eventTypes?, deviceImei? })` → `{ events, unreadCount, markAsRead, clearEvents }`. `eventTypes` is memoized via `useMemo` keyed on `eventTypes?.join('|')` so inline array literals don't cause re-subscription churn. `events` capped at `MAX_EVENTS` (50).
  - `useCommandDispatch({ imei })` → `{ sendCommand, pendingCommands, commandStatus }`. Dispatches via REST `commands.send` (returns `dispatchId`); tracks status via a `CommandStatusPayload` WS subscription. `commandStatus` is a `Map<dispatchId, 'pending'|'delivered'|'failed'>`.
- **`useWebSocketConnection` return shape** (spec §8.1): returns `{ isConnected, isReconnecting, connectionError, lastConnectedAt, connect, disconnect }` — surfaced from `useWebSocketStore` selectors. The abnormal-close path (graphql-ws `retryAttempts: Infinity`) is tested in `websocket-store.test.ts`, not the hook test.
- **Transport decision**: the spec data hooks wrap the existing `useWebSocketStore` (graphql-ws `Client` + Zustand), NOT the API-Client `WebSocketClient` (device HMAC, `@vyzorix/api-client/node`). The store is the browser-side WS transport; the API-Client `WebSocketClient` is device-side only.
- **API key signing secret (Domain A: client↔server request signing)**: API keys now carry a `signing_secret` (migration 055, `signing_secret TEXT NOT NULL DEFAULT ''` on `api_keys`). The secret is a deterministic SHA-512 hex derivation of the full API key value (`deriveAPIKeySigningSecret` in `api_key_service.go`), generated at `GenerateKey`/`RotateKey` time and returned to the client as `APIKeyWithFullKey.SigningKey` (`json:"signing_key"`). The client derives the same secret from the full key it already holds, so no separate secret distribution is needed. `ValidateKey` loads `SigningSecret` onto the domain `APIKey` (`json:"-"`, never serialized in list responses). `TenantAPIKeyAuth` middleware stores it in the gin context as `api_key_signing_secret`; `SessionSignatureMiddleware` reads it (falling back through session → API key → reject) and uses it as the HMAC key for `X-Vyzorix-*` header verification via `ReadAndVerify(request, apiKeyID)` — so API-key-authenticated requests are bound to the same request-signing scheme as session auth. Legacy keys (empty `signing_secret`, pre-migration) and legacy sessions (empty `SigningKey`) are allowed through unsigned until rotated. See `DOCUMENTATION/DEVICE_COMMANDS_AND_SIGNING.md` for the 3-domain signing model (A: client↔server `X-Vyzorix-*`, B: device↔server `X-Client-ID`/hmac_* query params, C: server→device command frame fields).
- **WebSocket domain layer** (`packages/API_Client/src/domain/realtime/`): `realtime-entity.ts` defines `WSCommandType` (reuses `PresetCommandType` values: `FORCE_SPEAKER`/`RESET_AUDIO_HAL`/`TOGGLE_CAPTURE`/`REINIT_PROJECTION`/`DUMP_FLIGHT_DATA`/`UPLOAD_CRASH_ZIP`/`SET_LOG_LEVEL`/`WAKE_UP_UPDATER`), `WSCommandPriority` (`'high'|'normal'|'low'`), and the `WSCommand` domain type (`command: WSCommandType`, `parameters`, `priority`). `realtime-validators.ts` has `validateTelemetry` (range checks), `validateEvent` (known event types), `validateCommand` (known command + priority types). NOTE: `WSCommand` is the domain type only; the WS data layer uses a separate `WSCommandPayload`.
- **Realtime test infrastructure**: `src/test/hooks/use-realtime-hooks.test.ts` uses a `FakeWebSocket` (hand-rolled graphql-transport-ws protocol) + real `useWebSocketStore` + real hooks (no vi.mock). Key gotchas:
  - `FakeWebSocket.receiveMessage` must use `dispatchEvent(new MessageEvent(...))` ONLY — calling `onmessage?.(...)` directly AND `dispatchEvent` double-delivers every frame (the existing `websocket-store.test.ts` FakeWebSocket has this bug but it doesn't assert counts so it never surfaced).
  - `afterEach` must `cleanup()` (unmount hooks) BEFORE `disconnect()` — unmounting first lets the graphql-ws sinks release cleanly against the live client.
  - The `useDashboardEvents` `eventTypes` `useMemo` fix (above) was discovered via an OOM: without it, inline `eventTypes` arrays caused exponential subscription churn (each render → new array → useEffect re-run → new subscription → `invalidateQueries` → re-render → …) that OOMed the worker at 4GB.
- **Domain validator tests**: `src/test/hooks/realtime-domain-validators.test.ts` — 35 unit tests for `validateTelemetry`/`validateEvent`/`validateCommand` (boundary values, out-of-range, unknown types, NaN, null/undefined). Pure functions, no React.
- **Connectivity hooks refactored** (`connectivity/use-connectivity.ts`): now consume `useConnectivityStore` (Zustand) instead of re-subscribing to the `@vyzorix/api-client` connectivity singleton per component. Exports `useConnectivity`, `useConnectivityState`, `useIsOnline`, `useOfflineQueueSize`, `useOfflineQueue`, `useCheckConnectivity`, `useFlushOfflineQueue`, `useClearOfflineQueue`, `useInitConnectivity`. Return shape changed `checkingConnectivity`/`flushingQueue` → `isChecking`/`isFlushing` to match the store.
- **API client barrel re-exports added** (endpoint-local types that were only reachable via the object-literal methods): `rest/device/index.ts` (`DeviceParams`/`DeviceSettings`/`ConnectionStatus`), `rest/logs/index.ts` (`LogParams`/`StatsParams`), `rest/commands/index.ts` (`CommandHistoryParams`), `rest/apikey/index.ts` (`CreateApiKeyInput`/`UpdateApiKeyInput`), `graphql/index.ts` (`export * from "./realtime"` for the subscription document constants). `rest/index.ts` uses `export * from "./<feature>"` for most features (so type re-exports flow through automatically); for `device` it uses explicit `export type { ... }` alongside the value export.
- **Typecheck**: webapp `tsc --noEmit` from `apps/VyzoriX_web` — **0 errors** as of 2026-08-15. The hooks+lib+providers+stores+tests layer is all clean. (Earlier pre-existing errors in `_shared/use-debounce.ts`, `_shared/use-pagination.ts`, and API_Client source files have been resolved.) The last batch of tsc fixes was in test files exposed by the auth-refactor (MFA/password/email endpoints split out of `rest/auth` into `rest/mfa`/`rest/password`/`rest/email` — see the auth-endpoints note below).
- **Test helper — shared QueryClient for cache-invalidation tests** (`apps/VyzoriX_web/src/test/helpers/render-hook.tsx`): `renderHookWithQueryClient` now accepts an optional `queryClient` in its options (`RenderHookOptions<P> & { queryClient?: QueryClient }`). By default each call creates its own QueryClient (isolated cache). To test cross-hook cache invalidation (e.g. a mutation in hook B invalidating hook A's list query), pass the SAME `createTestQueryClient()` instance to both `renderHookWithQueryClient` calls: `const qc = createTestQueryClient(); const list = renderHookWithQueryClient(() => useApiKeys(), { queryClient: qc }); const mut = renderHookWithQueryClient(() => useCreateApiKey(), { queryClient: qc });`.
- **Auth endpoint split (login-result discriminated unions)**: `LoginResult = LoginSuccess | LoginMFARequired` and `LoginWithTokensResult = LoginWithTokensSuccess | LoginWithTokensMFARequired` (in `packages/API_Client/src/vyzorServer/rest/auth/rest-auth-endpoints.ts`). The MFA variants have `mfaRequired: true` and NO `success`/`data` fields. Tests consuming these MUST narrow before accessing `.success`/`.data` — pattern: `if ('mfaRequired' in result) throw new Error('unexpected MFA required');` then access the success branch. Under `noUncheckedIndexedAccess`, array element access like `result.sessions[0].id` errors — bind to a local (`const s = result.sessions[0]; expect(s).toBeDefined(); expect(s?.id)...`). Mock fixtures for org-scoped types must be explicitly typed (`const MOCK_ORG: OrganizationInfo = {...}`) or `role: 'admin'` widens to `string` and fails the `OrganizationRole` assignment; do NOT add fields absent from the entity (e.g. `MeResponse` has no `created_at`).

## TanStack Start dev server / SSR (`apps/VyzoriX_web`)
- **Dev server boots and SSR works**: `pnpm dev` (or `npx vite dev`) serves `/` with HTTP 200 and server-rendered HTML. `vite.config.ts` registers `tanstackStart({ server: { entry: "src/server.ts" } })`; `src/server.ts` = `createStartHandler(defaultStreamHandler)`, `src/client.tsx` = `hydrateRoot(<StartClient/>)`, `src/router.tsx` exports `getRouter()` (NOT a static `router` instance — the generated `routeTree.gen.ts` footer imports `getRouter` and the server entry calls `entries.routerEntry.getRouter()` per request). `src/start.ts` = `createStart(() => ({}))`.
- **KNOWN UPSTREAM BUG — node_modules patch required (lost on `pnpm install`!)**: `@tanstack/start-plugin-core@1.171.36` dev-server-plugin has two `isRunnableDevEnvironment(serverEnv)` instanceof guards that return `false` under Vite 7/8 because Vite loads the `RunnableDevEnvironment` class in two module-graph entries (main process vs module runner) — `instanceof` fails even though the env has a working `runner`. Result: SSR middleware silently skipped → 404 "Cannot GET /". This is TanStack/router issue #7614. **Workaround applied**: patched `node_modules/.pnpm/@tanstack+start-plugin-core@1.171.36*/dist/esm/vite/dev-server-plugin/plugin.js` to use a duck-type check (`serverEnv.runner && typeof serverEnv.runner.import === 'function'`) instead of `isRunnableDevEnvironment`. A `.bak` of the original sits next to it. **This patch is in node_modules and WILL be lost on reinstall** — re-apply after `pnpm install`, or wait for the upstream fix (#7614) to land in a new `start-plugin-core` release.
- **`@apollo/client` SSR CJS interop fix** (`apps/VyzoriX_web/fix-apollo-ssr-plugin.ts`): `@apollo/client@3.14.1` ships CJS-first (`main: main.cjs`, `exports: null`), so Vite's SSR module runner (Node-native ESM resolution) loads the CJS build and named imports like `{ gql }` / `{ Observable }` throw "Named export not found". The TanStack Start plugin OWNS `environments.ssr.resolve.noExternal` (user `environments.ssr` config is overwritten, not merged), so top-level `ssr.noExternal` / `environments.ssr` config does NOT work. The fix is a `configResolved` (enforce: post) plugin that appends `["@apollo/client", "@apollo/client/*", "graphql", "graphql-tag", "zen-observable-ts"]` to the FINAL resolved `config.environments.ssr.resolve.noExternal`, forcing Vite to transform these deps for SSR (CJS→ESM). This is a permanent, legitimate vite plugin — keep it.
- **Vite version**: root `package.json` `vite: ^7.3.5` (aligned with webapp `^7.3.1`). The instanceof bug reproduces on BOTH Vite 7 and 8; version is NOT the cause. Do NOT chase Vite 8 — the plugin patch is the real fix.

## Go API (`apps/api`) storage layer
- **Dual backend via a single `*storage.SQLite` handle.** `internal/infrastructure/storage/sqlite.go` is backend-agnostic: `Open(cfg)` picks SQLite (local file, `mattn/go-sqlite3` CGO driver) or Turso (remote libSQL over HTTP, pure-Go `tursodatabase/libsql-client-go` driver) from `cfg.Backend` (auto-detected: turso when `TURSO_DB_URL` set). Both drivers are imported side-by-side (`sqlite3` + `libsql`); both register with `database/sql`.
- **One migration registry, two backends.** `runMigrations(db)` runs the same SQLite-compatible DDL against either backend via the `schema_migrations` ledger. NEVER fork a separate Turso migration path — that was the weakness of the audio-scope-view reference project. libSQL is a superset of SQLite DDL.
- **The schema lives in `internal/infrastructure/storage/migrations/`.** One file per domain (`devices.go`, `organizations.go`, `notifications.go`, …), each declaring a `Group` whose `Steps` are that domain's schema changes. `registry.go` holds `Groups` (one line per domain) and `Steps()`/`ByID()`; `runner.go` holds the ledger and `Run`. **`sqlite.go` contains no DDL at all** — it calls `runMigrations` (`migrations_runner.go`), which delegates to `migrations.Run`. **Adding a table or column to an existing domain means appending a `Step` to that group's `Steps` slice — no new file, no version number.** Only a new domain needs a new file, plus one line in `Groups`.
- **The ledger is keyed by step name, not by version.** `schema_migrations(name TEXT PRIMARY KEY, seq INTEGER, applied_at INTEGER)`; `seq` is only a sort key (`Step.Seq` carries the old version number) and is reported by the support bundle. A step whose `Seq` is 0 runs after every existing step. Because identity is the `ID` string, renaming a Go function or moving a step between files never re-applies it. A version-keyed ledger from before this change is converted in place on open (`convertLegacyLedger`): the old runner skipped everything at or below `MAX(version)`, so that one number describes the applied set — including 92/93, which were folded into 91 and no longer exist as steps.
- **Never edit a step that has already shipped.** Editing its SQL does not re-run it anywhere; it only changes what a brand-new database gets. Fixes go in a new step at the end of the domain's group. Guard destructive or conditional DDL (`PRAGMA table_info` / `sqlite_master` checks) — the shared guards live in `migrations/shared.go` (`tableExists`, `columnSet`, `tableHasColumns`, `addColumnIfMissing`, `isDuplicateColumn`, `quoteIdent`, `renameTableIfExists`, …).
- **Moving an existing database onto a rebuilt schema**: `python3 tooling/scripts/copy-db-data.py --from old.db --to new.db` (run with `--dry-run` first). The target must be built by the current chain — boot the API once against an empty `DATABASE_URL`, then stop it. The script matches tables by name, inserts only the columns both sides share (so columns the schema dropped are discarded), skips `schema_migrations` and `server_locks`, refuses to write into a target that already holds rows unless `--force`, and ends with `integrity_check` + `foreign_key_check`. It reads a temp copy of the source, so the original and its WAL are never opened.
- **Merging two live databases**: `python3 tooling/scripts/merge-db-data.py --into main.db --from other.db` (run with `--dry-run` first). Rows match by primary key — or by whole row for `failed_login_attempts`, the one table without one. A key present on both sides is never duplicated: left alone by default, overwritten with `--on-conflict=source`. Rows that exist only in the source are inserted. The two databases will disagree in ways a key match cannot fix (the same email under two user ids, the same token hash under two session ids); those rows fail the target's UNIQUE indexes and are reported per row instead of being dropped, and the run exits 2. Idempotent, so rerun after resolving them. Stop the API against the target first — the merge writes in one transaction and the running process holds the WAL.
- **Turso needs `apps/api/cmd/dbmerge`, not the Python scripts.** `tooling/scripts/*.py` use Python's `sqlite3` module and `ATTACH`, so they only reach local files; `ATTACH` cannot span hosts either. `go run ./cmd/dbmerge --from <src> --to <dst>` takes a file path or a `libsql://` URL on **either** side (token via `--from-token`/`--to-token` or `$TURSO_AUTH_TOKEN`) and reuses the same two drivers as the API. Same semantics as `merge-db-data.py` (key match, `--on-conflict`, `--dry-run`, `--table`), but pages rows instead of using `ATTACH`. Verified Turso → local on the live database: 10,970 rows in ~9s, `integrity_check: ok`, zero FK violations. Writing to Turso was deliberately not exercised.
- **The live Turso database is behind the code.** On 2026-11-30 it reported 61 tables and a version-keyed ledger at `MAX(version)=86`, against 70 tables / 106 name-keyed steps locally. Booting the current binary against it converts the ledger and applies steps 87→108 — a real schema change on a live database, not something to do casually. Until that happens, copying local data into it silently drops the columns the newer steps add (`avatar_url`, `disabled_at`, `push_subscriptions`, …); `dbmerge` prints those as "dropped columns in <table>: …" on stderr.
- **Applying the chain without starting the server**: `go run ./cmd/migrate --url libsql://… --token "$T"` (or `--path file.db`). It opens storage exactly as the API does, so it converts a version-keyed ledger and applies pending steps, then exits — no HTTP server, no workers. An explicit `--path`/`--url` beats `$TURSO_DB_URL`, so a shell that has the Turso URL exported cannot be tripped into migrating production by accident.
- **The live Turso database was migrated to this layout on 2026-11-30.** It was at 61 tables / `MAX(version)=86` with a version-keyed ledger; `cmd/migrate` converted the ledger and applied steps 87→108 (20 steps, 11 new tables), then `rename_residual_operator_columns`. Verified afterwards: 72 tables, 107 ledger rows, `integrity_check: ok`, 0 FK violations, and every pre-existing table kept its exact row count (users 4, audit_logs 2100, device_events 4572, telemetry 2767, …). Two tables exist only on the remote and in no migration: `frontier` and `visited` — leftover scratch tables, left alone.
- **085 missed two tables and could not be edited.** Its `operator_id → user_id` rename list predates `device_group_members` and `user_settings`, so a database created before the rename kept `operator_id` while the repositories query `user_id` (`user_storage.go`, `device_group_storage.go`, `grants_repository.go`) — user preferences and team-scoped grants failed with "no such column: user_id". Fixed by appending `rename_residual_operator_columns` to `migrations/users.go` rather than editing 085. This is the exact case the append-only rule exists for.
- **The app runs overlays in sheet mode, so a nested popover inside a menu cannot work.** `OverlayProvider` is never mounted in `apps/VyzoriX_web`, so `useOverlay()` returns the fallback `presentation: 'sheet'` — every combobox and menu renders as a modal `OverlaySheet`, not a dropdown. A `Portal` rendered from an option row therefore lands *behind* that modal (z-index tooltip 1040 vs modal 1060) and the sheet closes under it. The picker's per-row ••• sets a selected row and renders the action in the combobox **footer**, which is inside the sheet. `ComboboxOption.trailing` carries the ••• into the row without the row's own click handler firing.
- **The picker's per-row ••• menu is portalled, not nested.** A `Menu` (or any absolutely positioned popover) rendered inside a combobox option row is invisible: the combobox menu is `position: fixed` with `overflow: hidden` and its scroll area has `overflow-y: auto`, so the dropdown is clipped and clicking looks like it does nothing. The picker therefore renders its row actions into a `Portal` at fixed coordinates taken from the button's rect. `ComboboxOption.trailing` exists so the ••• can live in the row without the row's own click handler firing.
- **Leaving an organisation archives the membership; an invitation restores it.** `POST /organizations/:id/leave` (self-service — no `members.write`, the org middleware already requires an active membership) calls `MemberService.LeaveOrganization`, which marks the row `removed` with `removed_at` instead of deleting it. The organisation keeps every record (they are keyed to the organisation), and the row keeps its id and `joined_at`, so `AcceptInvitation`/`AddMember` find it and call `Rejoin()` rather than inserting — that is what puts someone back where they left. A sole super_admin cannot leave. `Removed → Active` is now a legal lifecycle transition (it was `{}`). The lookups used for this are `FindIncludingRemoved`, because `FindByUserAndOrg`/`FindByOrganization` filter to `status = 'active'` and cannot see an archived row.
- **099 dropped `UNIQUE(organization_id, user_id)`.** Its table rebuild recreated only the two plain indexes, so nothing stopped two memberships for one person in one organisation — which is exactly what leave+reinvite would create. Step `organization_members_unique` collapses duplicates (active > suspended > removed, then newest join) and creates `idx_org_members_org_user`.
- **Two separate organisation limits.** `MaxCreatedOrgsPerUser = 2` caps how many organisations a user may *create* (counted by `organizations.created_by` among their active memberships). `MaxActiveMembershipsPerUser = 5` caps how many they may be an active member of at all, however they got there. Creating checks both — a user invited into five organisations cannot create a sixth — while `AcceptInvitation` checks only the membership cap, so a user at the creation cap can still be invited. Errors: `ErrMaxCreatedOrgsReached` / `ErrMaxActiveMembershipsReached`; `ErrMaxOrgsReached` is a deprecated alias for the first. Guarded by `internal/application/organization/organization_limits_test.go`.
- **Create-organisation UI**: `/organizations/new` (`ui/pages/organizations/create-organization-page.tsx`), reached from a "Create organisation" footer inside the picker menu (`Combobox` grew a `footer` slot plus controlled `open`/`onOpenChange` so the menu can close itself before navigating). The entry is hidden once the user owns `MAX_CREATED_ORGS` (`lib/organization/limits.ts`, mirrored from the Go constants). The API requires a non-empty `description`, so the form marks it required rather than letting the request 400.
- **Switching organisation is a server call, not a header swap.** `OrganizationContext` (`middleware/org_context.go`) resolves the authoritative org from the *session* (`SelectedOrganizationID`) and returns **400 "organization does not match the authenticated credential"** when the client's `X-Organization-ID` disagrees. So changing the header alone breaks every request — which is exactly what happened after creating an org and after switching in the picker. The client must `POST /v1/auth/organizations/select` first (`useSelectOrganization` in `hooks/auth/use-me.ts`, which sets the local org in its `onSuccess`), and only then does the local context follow. Order matters: calling select while already carrying the *new* header also 400s.
- **Three independent rate-limit buckets**, all per client IP and refilled over a minute: `RATE_LIMIT_REQUESTS` (public group), `AUTH_RATE_LIMIT_REQUESTS` (`/v1/auth/*` — login, register, and the `/v1/auth/me/*` account routes that share the group), `TENANT_RATE_LIMIT_REQUESTS` (every authenticated `/v1` tenant route, including `/graphql`). `TenantLimiter` is built in `WireMiddleware` and used by `tenantGroup`/`gqlGroup`; before the split, tenant traffic shared the 60/min auth bucket and the SPA exhausted it on one page load. `.local-dev/api.env` sets 1200/300/1200.
- **Audit entries need an actor and an org, and the request context carries both.** `audit.LogEvent` fills `OrgID` from `audit.WithOrg` and `UserID`/`ActorType` from `audit.WithActor`. `OrganizationContext` stamps the org; `middleware.AuditContext()` (on the tenant group, after auth) stamps the actor. Before that, services that audit below the handler layer — service accounts, for instance — wrote rows with an empty `user_id` and `org_id`, which an org-scoped activity log can never show. The presenter's `AdminAction` already did this for handlers; the middlewares close the gap for everything else.
- **Service-account tokens are 256 characters** (`vxyz_sa_` + 186 random bytes as base64url = 8 + 248). See `serviceAccountTokenBytes` in `application/serviceaccount`.
- **Service-account permissions are scoped to the caller, not just to the org.** The routes already required `service_accounts.read`/`.write` (verified: an operator gets 403 on create), but two gaps remained. (1) The client rendered write affordances to every role — now gated on `can('service_accounts.write')` in both SA pages and the token menu; read pages stay visible because every role holds `service_accounts.read`. (2) A token could be minted with more permissions than its creator: `GET /service-accounts/roles` is filtered by the caller's evaluator (`Evaluator.GrantableFixedRoles` / `GrantableOrgRoles`), and `assertGrantable` refuses the same thing server-side on create/update, so a hand-crafted request cannot escalate. The evaluator is stashed on the gin context by `checkOrgScope` (`middleware.ContextKeyPermissionEvaluator`) so the guard and the picker cannot disagree. Fixed roles are checked at each action's own scope (`RequiredScope`), not at `org:*` — otherwise every device role looks ungrantable.
- **Reading a service account does not include its tokens.** `GET /service-accounts/:id/tokens` requires `service_accounts.write`, not `.read`: key prefixes, expiry and last-use are credential fingerprints, so a reader can open the account page but sees a "token management needs the management permission" note instead of the table (and the query is disabled, so no request is fired). Verified as operator: `GET /service-accounts` → 200, `GET /service-accounts/:id/tokens` → 403. The row menu also reads "View" rather than "Manage" without the grant.
- **The organisation preference defaults are read from `/organizations/:id/preferences`, not `/:id/settings`.** `/:id/settings` is the admin document — a viewer or operator gets **403** on it, which is why the tab showed "Could not load the organisation defaults". `/:id/preferences` is member-readable (settings.read) and also returns `enforced` keys. The tab additionally degrades gracefully: on a failed load it keeps the form visible, disabled, with the reason above it rather than replacing the panel with an error.
- **UI copy never names a permission identifier.** No "requires the settings.write permission" anywhere: read-only notices say what the reader can see ("You can only see which capabilities this organisation switches off, and when"), and the access-denied page no longer interpolates `anyOf.join(', ')` into "Opening it needs one of: members.read, members.write" — it says the role does not include access and to ask an administrator. Identifiers stay in code (`can('…')`), out of prose.
- **Organisation settings are read-only for non-writers, not just erroring on save.** Every detail page (capability, membership, retention, notification) already carried `disabled={readOnly || isSaving}` on its controls — inputs, switches, day toggles, and the severity radio (which needed `disabled` per option, since `RadioButtonGroup` has no group-level prop). The gap was the **Save button**, which stayed visible and dead; it is now not rendered when `readOnly`. The danger zone already hides Pause/Delete from non-super-admins.
- **Preference pages gray out instead of erroring.** `PreferencesForm` takes `readOnly`; when set, every control is disabled and the Save button is hidden. The organisation defaults tab passes it when the caller lacks `settings.write` — previously it showed a "Read only" notice but left the controls live, so the only feedback was a 403 toast on save. The personal `/profile` preferences tab needs no gate: `PATCH /v1/me/preferences` has no `requireScope` (it writes only the caller's own settings).
- **A token can be renamed.** `PATCH /service-accounts/{id}/tokens/{token}` already updated roles; a body carrying only `name` is treated as a rename (`Service.RenameToken`) and leaves the roles alone, so a rename can never strip a token's permissions. Names stay unique per service account (`assertTokenNameFree` → `ErrDuplicateTokenName` → 409), and the rename is audited as `service_account_token_renamed`.
- **Service-account rows collapse ID, token count and Created into a `•••` menu** (`Menu` with `value` for the read-only entries, `settings` icon for Manage) and hide the token count below `sm`, so the row fits a phone.
- **Repository layer is unchanged across backends.** All repositories take `*sql.DB`; the libSQL driver implements `database/sql` fully, so `Querier`/`WithTx`/`TxManager` work identically. Transactions pull the `*sql.Tx` from context via `transaction.TxFromContext(ctx)` — executing through `s.DB()` inside a `WithTx` body DEADLOCKS the single-writer SQLite pool (conn held by the tx, body waits for a free conn).
- **Config**: `config.Config` carries `DatabaseBackend`, `TursoDatabaseURL`, `TursoAuthToken`, and pool tuning (`DatabaseMaxOpenConns` etc.). `ResolvedDatabaseBackend()` resolves `auto|sqlite|turso`. `validateDatabaseConfig()` enforces that turso requires URL+token and rejects `http://` in production. Wire DI builds the `storage.Config` in `apps/api/internal/api/wire/providers.go::buildStorageConfig` and `ProvideSQLite(cfg, logger)`.
- **Production hardening on the Turso path**: configurable pool (default 16/8 open/idle, 30m lifetime, 5m idle), `RequestTimeout`-bounded pings, a background health-check goroutine (stopped by `Close()`), `Info()` metadata for `/health` that redacts the auth token from the URL. Auth token is appended to the libSQL DSN as `?authToken=` and never logged.
- **Tests**: `internal/infrastructure/storage/sqlite_test.go` covers local file open+migrate, tx commit/rollback, nil-config and missing-credential guard, and a live `TestOpenTurso_Remote` (skipped unless `TURSO_DB_URL` + a token env var are present; prefers `TURSO_VYZOR_SCOPE_DB_TOKEN` then `TURSO_AUTH_TOKEN`). Run Go tests with `CGO_ENABLED=1` (sqlite3 is CGO).
- **Docker**: `apps/api/Dockerfile` builds with `CGO_ENABLED=1`. The libSQL pure-Go driver coexists fine.

## Live-testing findings & fixes (dual-storage Turso validation)
Bugs surfaced by running the full request flow against Turso cloud and fixed. All were schema/context bugs that local SQLite either masked or would also hit; Turso's stricter remote-driver behavior exposed them.

- **Migration v48 `add_devices_model_column`** (`048_device_model.go`): the domain `Device`, `deviceColumns`, and the device INSERT/UPDATE all reference a `model` column that no prior migration created. Fresh-schema SELECT failed with "no such column: model" → 500 on `GET /v1/device/status`. Idempotent ALTER via `PRAGMA table_info`.
- **Migration v49 `relax_devices_command_secret_null`** (`049_relax_command_secret_null.go`): `devices.command_secret TEXT NOT NULL` (legacy plaintext column) but `DeviceRepository.Create` never sets it (only `command_secret_hash` is written). Every device creation failed with "NOT NULL constraint failed: devices.command_secret". Table rebuild (shadow copy + copy + rename) makes the column nullable; preserves all other columns/indexes; idempotent via `PRAGMA table_info`/`foreign_key_list`.
- **Migration v50 `fix_device_settings_fk`** (`050_fix_device_settings_fk.go`): migration 042 created `device_settings` with `FOREIGN KEY (device_imei) REFERENCES devices(imei)`, but `devices` has no `imei` column (IMEEI lives in `devices.id`). The malformed FK blocked ALL device deletion ("foreign key mismatch") and CASCADE never fired. Table rebuild corrects the FK to `devices(id) ON DELETE CASCADE`. Idempotent.
- **`checkDeviceStatus` error sentinel mismatch** (`application/inbox/inbox_service.go`): compared `err != device.ErrNotFound` (domain sentinel) but the injected `DeviceLookup` is `*deviceapplication.Service`, which returns `application.ErrDeviceNotFound` (different variable, same message). `POST /v1/device/inbox` returned 500 instead of proceeding. Fixed to `errors.Is` against both sentinels; added `deviceapp` import.
- **Idempotency record silently dropped on Turso** (`api/middleware/idempotency_key.go::storeIdempotencyRecord`): the async store goroutine used `c.Request.Context()`, which is cancelled the instant the response is written. libSQL (Turso) honors context cancellation → the INSERT aborts → no idempotency record persisted → retries re-execute the handler and hit the domain 409 instead of replaying the cached 201. Fixed: detached `context.WithTimeout(context.Background(), 10s)` for the async write, with error logging. This was Turso-specific in impact (local CGO SQLite file I/O ignores context cancellation).
- **Run order**: every step is flattened from the domain groups by `migrations.Steps()` and sorted by `Seq`. The `schema_migrations` ledger records the step `ID`, so the chain is append-only by name rather than by number.

## Running the server against Turso (local dev)
- `cd /tmp/vyzorix-run` (or any dir with the built binary + a `start.sh` that sets `TURSO_DB_URL`/`TURSO_VYZOR_SCOPE_DB_TOKEN` from `keys.env`). `SSR_ENABLE_SSR=false ENABLE_SSR=false ./start.sh` (SSR off avoids the missing `./web` build dir warnings).
- Server on `:3000`. `/healthz` reports `database:"ok"` when the Turso ping succeeds.
- Valid test IMEI: must be 15-digit Luhn. Helper `/tmp/imei.py` generates valid ones (TAC `490154` + serial + Luhn check digit). FCM token validation requires ≥100 printable ASCII chars.
- Probe the live Turso DB directly: small Go programs under `database/sql` + `github.com/tursodatabase/libsql-client-go/libsql`, DSN = `TURSO_DB_URL?authToken=TURSO_VYZOR_SCOPE_DB_TOKEN` (fall back to `TURSO_AUTH_TOKEN`). `PRAGMA table_info`/`foreign_key_list` work over libSQL.
- Build: `cd apps/api && CGO_ENABLED=1 go build -o /tmp/vyzorix ./cmd/api`. Tests: `CGO_ENABLED=1 go test ./...` (all green). Vet: `CGO_ENABLED=1 go vet ./...` clean.

## Webapp test suite (vitest)
- **All green: 526 tests / 43 files** (as of 2026-08-15; was 167/16 — grew with the integration + MSW + auth-store + auth-hooks suites). Run: `cd apps/VyzoriX_web && npx vitest run` (or `pnpm test`). Config in `vitest.config.ts` (react + tsconfigPaths plugins, jsdom env, `src/test/setup.ts`).
- **Mocking @vyzorix/api-client**: stores import authContext/initConnectivityMonitor at MODULE LOAD time (module-level createStore calls authContext.getState() in buildSnapshot). Mocks MUST be hoisted via vi.hoisted() and provide ALL transitively-needed exports (authContext with getState/getLockoutState/onChange/setFromLoginWithTokens/etc, initConnectivityMonitor returning a monitor, getConnectivityMonitor, getCurrentOrganizationId). Missing any -> [vitest] No "X" export is defined on the mock at store init.
- **Throwing hooks**: with testing-library/react v16 + React 19, result.error is NOT populated when a hook throws during render. Wrap hook call in try/catch inside renderHook and return the caught error as the result value.
- **use-connectivity.ts**: uses useShallow from zustand/react/shallow to prevent infinite re-renders when selecting multiple fields from useConnectivityStore.
- **tooling/vite/config.mjs**: the `defineViteConfig` helper (proxy map + sourcemaps). The app casts the plugins array `as never` to bypass a duplicate-vite-instance type mismatch (two vite@7.3.5 instances exist due to lightningcss 1.32 vs 1.33 peer deps).
- **Type fixtures**: PresetCommandType values are uppercase ("FORCE_SPEAKER", "RESET_AUDIO_HAL", etc). OffsetPagination requires a hasMore: boolean field. DeviceSettings has no `name` property (use fcmEnabled, thresholds, etc).
- **Test script**: "test": "vitest run" in webapp package.json.

## Multi-Client API Key System (Server → API Client → Web App)
Three-layer implementation for the multi-client API key feature (super-admin "all keys" view, global stats, user-scoped key management, developer API client).

### Server (Go — `apps/api`)
- **Super-admin routes** (`internal/api/handlers/admin/key_admin_handler.go`, registered in `server_routes.go` under `r.Group("/admin/api-keys")` with org-context + RequireSuperAdmin middleware):
  - `GET /v1/admin/api-keys` — `ListAllKeys` (supports `page`, `limit`, `user_id`, `search` query params)
  - `GET /v1/admin/api-keys/user/:userId` — `GetUserKeys` (page, limit)
  - `DELETE /v1/admin/api-keys/:keyId` — `ForceRevokeKey`
  - `GET /v1/admin/api-keys/stats` — `GetGlobalStats` (rich: total/active/revoked, requests_by_scope, top_operators, total_operators, max_per_month)
  - `GET /v1/admin/api-keys/stats/user/:userId` — `GetUserStats`
- **Service**: `internal/application/keys/api_key_service.go` — `ListAllKeys(ctx, page, limit, operatorID, search)`, `GetGlobalStats(ctx)`. Repository needs `ListAllWithUser` + aggregate count methods.
- **Entity**: `internal/domain/api_key_entity.go` — `GlobalAPIKeyStats` struct. Keep field alignment clean (govvet fieldalignment runs in golangci-lint).
- **Tests**: `internal/application/keys/api_key_service_test.go` covers ListAllKeys filters + GetGlobalStats.
- **fieldalignment**: pre-existing structs may fail `govet/fieldalignment` in golangci-lint. Fix with `go install golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment@latest` then `fieldalignment -fix ./internal/<pkg>/`. Verified safe (pure field reorder, no behavior change).

### API Client (`packages/API_Client`)
- **Domain layer** (`src/domain/apikey/`): `apikey-entity.ts` (ApiKey, ApiKeyScope, ApiKeyWithSecret, ApiKeyListResult), `apikey-validators.ts` (validateApiKeyName with regex, validateExpiryDays with Number.isInteger, validateCreateApiKeyRequest, validateUpdateApiKeyRequest), `apikey-mappers.ts` (parseScope, apiKeysFromRaw, etc), `admin-types.ts` (AdminApiKey, AdminApiKeyListResult, GlobalApiKeyStats, OperatorApiKeyStats, TopOperatorStat + Raw* counterparts), `admin-mappers.ts` (adminApiKeyFromRaw, globalApiKeyStatsFromRaw, etc). Barrel `index.ts` re-exports all.
- **Raw pagination**: `RawPagination` (in `_shared/domain-pagination.ts`) requires `totalPages` (camelCase), with `total_pages` as optional snake_case alias. Raw result types MUST use `RawPagination` for their `pagination` field, not inline `{ total_pages }` — else `paginationFromRaw` type-mismatches.
- **REST endpoints**: `src/vyzorServer/rest/admin/admin-endpoints.ts` exports `admin` object: `listAllKeys({page,limit,operatorId,search})`, `getOperatorKeys(operatorId, page, limit)`, `forceRevokeKey(keyId)`, `getGlobalKeyStats()`, `getOperatorKeyStats(operatorId)`. All use domain types + mappers. Exported via `rest/admin/index.ts` → `rest/index.ts` → package root.
- **Developer client**: `src/vyzorServer/client/developer-client.ts` — fetch-based (native fetch, aligned with connectivity-monitor/request-batcher), uses `X-API-Key` header, `onUnauthorized`/`onRateLimited` callbacks. Config import path from `src/vyzorServer/client/` is `../config` (NOT `../../config`). Client barrel `src/vyzorServer/client/index.ts` → `src/vyzorServer/index.ts`.
- **tsc**: `npx tsc --noEmit --ignoreDeprecations 6.0` (tsconfig has a pre-existing `baseUrl` TS5101 deprecation warning unrelated to our code; silence with `--ignoreDeprecations 6.0` to see real errors). eslint: `npx eslint src`. Both must be 0.
- **eslint globals**: `eslint.config.js` globals must include `fetch`, `Headers`, `Request`, `Response`, `RequestInit` (all `"readonly"`) for browser API usage in node-targeted code.
- **No test runner in this package** (no vitest/jest devDep, no test script). Coverage comes from the web app integration tests (MSW + real hooks exercising the real client code path).

### Web App (`apps/VyzoriX_web`)
- **User hooks**: `src/hooks/apikey/use-api-keys.ts` — spec-compliant §5.2-5.6:
  - `useApiKeys(params?)` → `useInfiniteQuery` with `getNextPageParam` (PAGE_SIZE=20). Returns a **flattened** object: `{ keys, pagination, monthlyLimit, keysCreatedThisMonth, isLoading, isFetchingNextPage, hasNextPage, error, fetchNextPage, refetch }` — NOT the raw query result. Keeps org gating (`enabled: organizationId !== null`).
  - `useCreateApiKey()` → returns `{ createKey, isCreating, createdKey, error, validationErrors, reset }`. Validates via `validateCreateApiKeyRequest` before the request; on failure throws `{ validationErrors }` and surfaces them via state (never hits the server).
  - `useRevokeApiKey()` → **optimistic update** (`onMutate` snapshots + removes key from every cached infinite-query page + `onError` rollback), returns `{ revokeKey, isRevoking, pendingRevoke, error }`.
  - `useRotateApiKey()` → returns `{ rotateKey, isRotating, pendingRotate, rotatedKey, error, clearRotatedKey }`. `rotatedKey` holds the new full secret for the dialog.
  - `useUpdateApiKey()` → returns `{ updateKey, isUpdating, updatedKey, error, validationErrors, reset }`. Validates via `validateUpdateApiKeyRequest`.
- **Admin hooks**: `src/hooks/apikey/admin/use-admin-api-keys.ts` (spec §12.5 — `admin/` subdir). Hooks: `useAdminApiKeys(filters?)` (infinite query, flattened), `useAdminOperatorKeys(operatorId, page?, limit?)`, `useGlobalStats()` (staleTime 5min), `useAdminUserKeyStats(operatorId)`, `useForceRevokeKey()`. Note the spec names: `useGlobalStats` + `useForceRevokeKey` (NOT `useAdminGlobalKeyStats`/`useForceRevokeApiKey`). Barrel `src/hooks/apikey/admin/index.ts`; re-exported via `src/hooks/apikey/index.ts`.
- **Query keys**: `src/lib/query-keys.ts` — hierarchical `apiKeysQueryKeys` (all, lists, list, details, detail) + `adminApiKeysQueryKeys` (all, lists, list, operatorKeys, stats, operatorStats). Use these for invalidation (NOT hardcoded `['api-keys']`). The flat `apiKeys()/apiKey()` factories are retained for backward compat. `apiKeysQueryKeys.list(params)` takes `Record<string, unknown>`; pass a typed params interface by spreading (`{ ...params }`).
- **Infinite-query optimistic update gotcha**: `setQueriesData` for an infinite query receives the **`{ pages, pageParams }`** shape, NOT a single page. The revoke `onMutate` must `pages.map(...)` and filter each page's keys — filtering a single `ApiKeyListResult` crashes with "Cannot read properties of undefined (reading 'filter')".
- **useInfiniteQuery + options type**: don't pass `Omit<UseQueryOptions<...>>` as a second `options` arg to a `useInfiniteQuery`-based hook — the option types don't match (`UseQueryOptions` vs `UseInfiniteQueryOptions`), causing "No overload matches this call". The spec hooks take no options arg.
- **MSW handlers**:
  - `src/test/msw/vyzor-msw-handlers-apikeys.ts` (user) — list now does real pagination (slice + `total_pages = ceil(total/limit)`) so infinite-query `getNextPageParam` works.
  - `src/test/msw/vyzor-msw-handlers-admin-apikeys.ts` (admin) — mirrors the Go admin handler contract (snake_case, RFC3339, 204 force-revoke, rich stats). 8 seed keys across 3 users. `resetAdminApiKeyFixtures()` in beforeEach. Real pagination (slice + totalPages).
- **Tests**: `src/test/hooks/use-api-keys.test.ts` (user, 14 tests) + `src/test/hooks/use-admin-api-keys.test.ts` (admin, 14 tests). Integration tests (no vi.mock, real hooks + real client + MSW). Uses `renderHookWithQueryClient` + `createTestQueryClient` from `test/helpers/render-hook`. Tests assert the flattened return shapes (`result.current.keys`, `.monthlyLimit`, `.createdKey`, `.rotatedKey`, `.validationErrors`, `.pendingRevoke`).
- **Force-revoke cache-invalidation test gotcha**: the admin `listAllKeys` endpoint returns ALL keys (including revoked), so the list count doesn't change after a revoke. Can't `waitFor` on length — poll the specific key's `isActive === false` state INSIDE the `waitFor` callback (not after) to avoid stale-data races.
- **noUncheckedIndexedAccess: true** in tsconfig — array/object indexing returns `T | undefined`. Use optional chaining (`keys[0]?.name`); `requestsByScope.admin` is `number | undefined`.
- **vitest**: 596 tests / 47 files (was 556/45 before the websocket hooks + tests). Run: `cd apps/VyzoriX_web && npx vitest run`. New test files: `realtime-domain-validators.test.ts` (35 domain validator unit tests), `use-realtime-hooks.test.ts` (16 realtime hook integration tests).

## E2E Tests (Playwright)
- **Run**: `node node_modules/.pnpm/@playwright+test@*/node_modules/@playwright/test/cli.js test --config playwright.config.cjs` (or `pnpm test:e2e` from root). Config: `playwright.config.cjs` (baseURL `http://localhost:3099`, workers: 1, fullyParallel: false).
- **Architecture**: Headless Browser → Proxy (:3099) → Go API (:3000). The proxy serves the test harness at `/__e2e__/index.html` which loads the API Client browser bundle. Tests exercise the real API Client (REST, GraphQL, WebSocket, developer-client) through the full proxy stack.
- **Harness**: `e2e/harness/index.html` + built JS bundle `e2e/harness/dist/vyzorix-api-client.browser.js`. Built by `e2e/vyzorix-e2e-harness-build.cjs` (uses tsup, NO Vite). Bundle is copied to `apps/VyzoriX_web/dist/client/__e2e__/assets/` which the proxy serves as static files.
- **6 spec files** in `e2e/*.e2e.spec.cjs`: harness, rest, developer-client, graphql, websocket, query-mismatch.
- **Developer client org context bug (FIXED)**: The developer client (`packages/API_Client/src/vyzorServer/client/developer-client.ts`) now accepts `organizationId` in `DeveloperClientOptions` and injects `X-Organization-ID` header on all requests. Without this, the Go API's `OrganizationContext` middleware returns 400 "organization context required" — the `TenantAPIKeyAuth` middleware sets `user_id` but NOT `ContextKeyOrganizationID` in the gin context (a user can belong to multiple orgs, so the API key alone doesn't specify which org). The developer client is stateless (no session, no cookies, no CSRF) — org ID must be passed explicitly.
- **GraphQL auth**: GraphQL endpoints (`/:org/graphql`, `/:org/graphql/batch`) require a session cookie (`cookieAuth` middleware). Without auth, they return 401 — which proves the route EXISTS (404 would mean route not registered = query mismatch bug). E2E tests accept 401/429 as "route exists" proof.
- **Rate limiting (429)**: The Go API's rate limiter (`authLimiter` + `apiKeyRateLimiter`) throttles rapid test requests. Tests accept 429 as a valid "path exists" status. The developer client throws "Rate limit exceeded" on 429 (with `onRateLimited` callback).
- **Test helper**: `e2e/helpers/e2e-helpers.cjs` — `loadHarness(page)` navigates to harness and exposes `fetchJSON`, `developerClient(apiKey, method, args, orgId)`, `developerRequest(apiKey, endpoint, init, orgId)`, `graphqlQuery(orgId, query, variables)`, `call(fnName, ...args)`.
- **Test credentials**: `TEST_API_KEY = 'vxyz_735ed9eea2cfda407db746f0492c1b2b1de89f32a84ba853253858e518615d6b'`, `TEST_ORG_ID = '38912763-0f82-42b8-a2a7-96f73ce79ac5'`.

## Role defaults & device surfaces (2026-12-03)
- **Role matrix:** `viewer` is read-only on safe resources (devices, alerts,
  annotations, updates, org settings); `operator` is read-only across every org
  resource; `admin` is read+write across every resource with **no delete**;
  `super_admin` is admin plus every delete level. `audit` and `hosted_apps` have
  no write level, so they stay read-only for admin too. Pinned by
  `internal/domain/permission/{defaults,catalog,device_surfaces}_test.go`.
- **One tab, one resource.** `internal/domain/permission/device_surfaces.go` is
  the single tab→resource mapping: overview→devices, commands→devices.commands,
  logs→devices.logs, metrics+telemetry→devices.telemetry,
  diagnostics→devices.diagnostics, apps→hosted_apps,
  settings→devices.settings (new resource; delete is devices.delete),
  terminal→devices.shell. `/v1/me/capabilities` returns it as
  `device_surfaces: [{key,read,write,delete}]`; the console renders tabs and
  controls from those flags only (`useCapabilities().canSurface`).
- **New resource `devices.settings`** (read/write/delete) gates the device
  settings tab; deregister stays `devices.delete`. Settings/thresholds routes
  moved from `devices.read/write` to `devices.settings.read/write`; tag writes
  moved to `devices.settings.write` (tag reads stay `devices.read`).
- **Route guards were missing** on several `/v1/device/*` routes (count, detail,
  command, pending, docker, shell, delete, connection-status, disconnect) and
  on command history. They now carry their resource guard; command cancel is
  `devices.commands.delete`, log/telemetry purge is the resource's delete level.
- **Stats route was nested twice.** `StatsHandler.RegisterRoutes` was handed the
  already-prefixed `/v1/dashboard` group and added another `/dashboard`, so the
  route lived at `/v1/dashboard/dashboard/stats` and the console's
  `/v1/dashboard/stats` 404'd → every estate count rendered 0. The handler now
  registers `GET /stats` on the group it is given; `dashboard_stats_routes_test.go`
  pins the path. The handler also maps the service's nested `devices` struct onto
  the flat `openapi.DashboardStats` (`total_devices`, `online_devices`,
  `offline_devices`, `pending_devices`) the contract expects.
- **swag output path:** run `swag init ... --output swag` from `apps/api` (not
  `--output apps/api/swag`, which writes to `apps/api/apps/api/swag`). A field
  whose type is a local slice-of-struct may need a compile-time
  `var _ openapi.Type` reference before swag emits it.

## Device read-only UX & two more device bugs (2026-12-03)
- **Diagnostics read path must not require device ownership.** The inspect and
  timeline handlers called `VerifyDeviceOwnership`, which required
  `device.UserID == caller`, so a non-owner operator with `devices.diagnostics.read`
  got 403. The route guard (`requireScope`) and the service's org check are the
  authority; the ownership check (and its dead `AuthorizationResponse`) is gone.
- **`device_events.user_id` is nullable.** Scanning it straight into
  `event.Event.UserID` (a string) 500'd every event list with "converting NULL to
  string is unsupported". Scan into `sql.NullString` in both `GetByID` and
  `scanEvents`; a NULL reads as an empty string. Pinned by
  `event_null_user_test.go`.
- **Rebuild + restart after a client build.** The proxy serves
  `apps/VyzoriX_web/dist/client` and loads `dist/server/server.js` once at start.
  After `npx vite build`, restart `tooling/dev/supervise.sh` or the proxy keeps
  the old module graph and 500s with `ERR_MODULE_NOT_FOUND` for a re-hashed
  server asset. `npx vite build` is preferred over `npm run build` (which runs
  `strip:comments` and rewrites source).
- **Read-only states get a description.** Device settings shows an `InfoBox`
  "Read only" when `settings.write` is absent, the danger zone shows "Restricted"
  when `settings.delete` is absent, and the device page lists hidden tabs under
  "Limited view". Buttons are hidden by `DeviceSurfaceAction`; the description
  explains why. Mirrors the organisation-settings `readOnly` pattern.

## Diagnostics is owner-only; telemetry contract alignment (2026-12-03)
- **Diagnostics exposes private device data, so it is owner-only.** The route
  still requires `devices.diagnostics.read`, then the handler requires
  `device.UserID == caller` (`Service.IsDeviceOwner`). `DeviceDetailResult`
  carries `owner_id` + `is_owner`; the client hides the Diagnostics tab and the
  overview action for non-owners, and a deep link to `?tab=diagnostics` falls
  back to Overview with a "Limited view" note. `owner_id` flows through
  `dto.DeviceDetailResponse` because the domain device is not returned directly.
- **Telemetry history JSON is the OpenAPI DTO.** `Query` used to return the
  legacy `QueryHistoryResponse` (`receivedAt` as an RFC3339 `time.Time`), while
  the annotation promised `openapi.TelemetryHistoryQueryResult`
  (`receivedAt` epoch millis). It now returns the OpenAPI shape via
  `telemetryHistoryEntries`; CSV still uses the legacy struct. The cache accepts
  both shapes. `CleanupOld`'s annotation was corrected from `SuccessResult` to
  `TelemetryCleanupResult`. Estate/history/cleanup all generate correctly after
  `swag init --output swag` + openapi3 + zod + orval.

## Bulk device commands (2026-12-03)
- **`POST /v1/devices/commands`** (`devices.commands.write`) takes
  `BulkDeviceCommandRequest{device_ids, command, args?, confirmation_token?}`,
  rejects >100 devices, and returns `BulkDeviceCommandResult{results:[{imei,
  dispatch_id?, status?, error?}]}`.
- Each device runs through the **single-device path** in an isolated gin context
  (`dispatchOne` in `command_bulk.go`), so validation, signing, risk gate,
  delivery and audit are identical; one failure becomes that device's `error`
  and never aborts the batch. The route uses `requireStrictHMAC` like the single
  command route.
- Client: the estate table has a checkbox column only when
  `canSurface('commands','write')`; selecting rows shows `DeviceBulkBar`, which
  sends a preset and renders the per-device result (`queued`, `sent`, or error).

## Device overview aggregate & secret audit (2026-12-03)
- **`GET /v1/devices/:imei/overview`** returns `DeviceOverviewResult` in one call.
  `device`/`status`/`connection`/`tags` always; `telemetry`+`metrics` only with
  `devices.telemetry.read`; `pending_commands` only with `devices.commands.read`;
  `recent_events` only with `devices.logs.read`. The handler reads the evaluator
  the route guard stashed (`ContextKeyPermissionEvaluator`) and omits sections
  rather than denying them. The client overview uses this single query; tabs keep
  their own queries for freshness.
- The overview telemetry is `openapi.TelemetryHistoryEntry` (camelCase:
  `riskScore`, `thermalTemp`, `bufferLevel`, `receivedAt`, `locationAvailable`).
  `DeviceHealthCard`/`DeviceLocationCard` were switched from the snake_case
  `TelemetryEntry`; zero metrics show `0` when telemetry exists (the fields are
  `omitempty`, so an omitted zero must not render as `—`).
- **"Limited view" does not flash.** It renders only after both the capability
  map and the device (ownership) have loaded; super_admin sees no notice. Copy is
  now `Limited view — You can only see these sections.`
- **Secret audit:** the device Apps tab and `/apps`/`/terminal` routes are still
  stubs. The provisioning credential dialog is write-only (the stored token can
  never be read back), declared secrets render `app/key` + set/missing only, and
  the only one-time secret reveal is service-account token creation (not device
  app data). No device/app secret value is rendered.

## Telemetry estate charts + active alerts (2026-12-03)
- **`/telemetry` (no `?imei=`) is now an estate dashboard**, not a table:
  summary stats (devices, reporting, online, averages) plus `RankedBars`
  charts for risk distribution, thermal status, storage utilisation and the
  highest-risk devices. Data is `GET /v1/telemetry/estate`; the `?imei=` branch
  still renders the device telemetry tab.
- **Overview `active_alerts` is wired.**
  `AlertStateRepository.CountActiveForDevice(ctx, orgID, deviceID)` counts
  `StateFiring` instances whose labels carry `device_id`; the overview handler
  includes the count only when the caller holds `alerts.read`. Pinned by
  `TestAlertStateRepository_CountActiveForDevice`.
- **Layer rule:** UI components import types through hooks, never directly from
  `@vyzorix/api-client`. `EstateTelemetryEntry` is re-exported from
  `hooks/telemetry`; `layer-boundaries.test.ts` fails otherwise.

## Modern telemetry charts (2026-12-03)
- Added `DonutChart` and `RadialGauge` to
  `packages/ui/src/components/Chart/Chart.tsx` (Recharts `PieChart`/`Pie` and
  `RadialBarChart`/`RadialBar`), exported from `@vyzorix/ui`.
- `/telemetry` (no `?imei=`) is a responsive 3×2 bento: risk-distribution donut,
  estate-load radial gauges (CPU/memory/battery/storage), device-mix donut,
  thermal-status `RankedBars`, storage-utilisation `RankedBars`, highest-risk
  devices `RankedBars`. Summary stats are Devices/Reporting/Online/Avg risk.
  The `?imei=` branch still renders the device telemetry tab.

## Updates pages (2026-12-03)
- `/updates` is now a tabbed page (`?tab=overview|versions|pushes|changelog`,
  `?pushId=` for detail). UI modules live under `ui/pages/updates/`:
  `updates-page.tsx` (shell + Sync/Push actions), `overview/`, `versions/`,
  `pushes/`, `changelog/`, and `components/` (latest-version, sync-status,
  webhook, recent-pushes, push-status badge, pagination, device picker, push
  dialog). The sidebar `pageTabs`/`appNav` labels match the same tabs.
- **Server extensions demanded by the UI:** `GET /v1/updates/history` now
  annotates the `status` query param (the handler already read it); the push
  detail service populates `sentAt`; `GET /v1/updates/webhook/info` is annotated
  and generated. The push dialog uses `GET /v1/devices` for target selection, so
  no new endpoint was needed.
- Client hooks: `useUpdateHistory` now forwards `status` to REST;
  `useWebhookInfo` added. `UpdateVersion`/`UpdatePush`/`SyncState` types are
  re-exported from `hooks/updates` so UI never imports `@vyzorix/api-client`.
- The page reuses `PermissionAction action="updates.write"` for Sync and Push;
  the push dialog supports immediate/scheduled installs and multi-device
  selection with per-device results in the history detail.

## Alerts contract (retired 2026-12-05)
- `documents/ALERTS_CONTRACT.md` was deleted. It described the target console
  before the feature shipped and had drifted from the code; the current contract
  is `DOCUMENTATION/ALERTING.md` (rules, instances, silences, policies,
  escalation, on-call, provider channels) plus `DOCUMENTATION/CONTACT_POINTS.md`.
- `documents/` still holds the older frontend/backend specifications and the
  remaining `*_CONTRACT.md` files; those are historical, not current state.

## Alerts Phase 1 (2026-12-03)
- `/alerts` is tabbed (Overview / Rules / History / Contact points) with
  `?tab=` and `?ruleId=`; the shell page-tab row is the only tab row. UI lives in
  `ui/pages/alerts/{overview,rules,history,contact-points,components}`.
- Overview derives firing/pending/no_data/error and enabled/disabled counts from
  `/alerts/rules`, shows firing instances, recent transitions and the contact
  point count. Rules support create/edit/duplicate/enable-disable/evaluate/delete;
  the form covers every server field (`on_no_data`, `on_error`,
  `notify_interval_seconds`, webhook, enabled). Rule detail shows instances and
  scoped history.
- **Org-wide history is annotated**: `GET /v1/alerts/history` now has
  `rule_id` + `limit`; the handler is split into `History` (org-wide) and
  `RuleHistory` (path id). `useOrgAlertHistory` consumes the generated hook.
- **Contact points use the organisation settings permission** (`settings.read` /
  `settings.write`), not a notification resource: the routes live under
  `/v1/notifications/contact-points` but are guarded by settings. The form is
  channel-aware (email `to`, webhook `url`, slack `webhook`), the secret is
  write-only, and an empty secret on update now preserves the stored one.
- All alert empty states use `EmptySurface`. The decisions that used to live in
  the retired contract are now in `DOCUMENTATION/ALERTING.md`: severity is
  first-class, silences are rule + instance, contact points are org-level,
  per-device fan-out is opt-in via `group_by`, retention is per organisation,
  and a rule may still carry its own `webhook_url`.

## Delivery-channel availability (2026-12-05)
- **Server answer:** `GET /v1/auth/me/notifications/channels` returns
  `DeliveryChannelsResult { channels: [{ channel, available, reason? }] }` in a
  stable order (email, webhook, slack). It is **account-scoped, not org-scoped**
  because provider credentials are instance-wide; that lets the profile pages,
  the org alert console and the invite modal share one answer. The handler is
  `notification.Handler.Channels`, backed by `Dispatcher.AvailableChannels()`
  (a channel without an `Available()` probe counts as available; a channel that
  is not registered counts as unavailable).
- `GET /v1/notifications/contact-points` now actually populates
  `email_available`; before this it was always omitted, so the client read it as
  `false` and disabled email tests even when email worked.
- **Client checker:** `hooks/notifications/use-channel-availability.ts` is the
  single source. `isAvailable(channel)` **fails open** — only an explicit
  `available: false` disables an action — and `channelDisabledHint()` produces
  the disabled-button title. It is reused by the contact-points tab (test
  buttons), the contact-point form (warning), profile email settings
  (save + event switches), the notifications tab (email channel switch) and the
  invite modal (send button).
- **Rule:** a surface that can trigger delivery disables the button and shows
  the server reason; it must not let the user click and collect a 500. A
  surface that can still succeed (saving an email contact point, editing prefs)
  keeps working but warns.

## Alerts Phase 3 — routing (2026-12-05)
- **Severity is first-class**: `alert.Severity` (`info|warning|critical`,
  default `warning`) on `alert.Rule`; stored on `alert_rules.severity` and
  returned as `AlertRule.severity`. Rules also carry static `labels` and
  `annotations` (JSON maps, max 32 entries). `Rule.MergedLabels(instance)`
  overlays instance labels on rule labels; instance labels win.
- **History is enriched**: `alert_events` gained `labels`, `severity` and
  `reason`; reads join `alert_rules.name` into `rule_name`. `describeTransition`
  explains every change ("condition held for Ns", "still firing; re-notified…",
  "condition cleared", "metric produced no data", …).
- **Notification policies** (`notification_policies`, migration seq 111) are
  org-scoped, ordered and match on rule, severity set and label subset.
  - Routing: enabled policies in `sort_order`; **first match wins**.
  - No enabled policies → legacy broadcast to every enabled contact point.
  - Policies exist but none match → **drop** (no delivery). The Routing tab
    warns about this and suggests a catch-all policy.
  - Endpoints: `GET/POST /v1/notifications/policies`,
    `GET/PATCH/DELETE /v1/notifications/policies/:id`, guarded by
    `settings.read` / `settings.write` (same authority as contact points).
    Audit: `notification_policy_created|updated|deleted`.
- **Evaluator bug fixed**: `emit` used to call the notifier only when
  `rule.WebhookURL != ""`, so a modern rule with contact points but no legacy
  webhook never delivered. It now always calls the notifier; destination choice
  belongs to the notifier.
- **Two notifiers coexist**: `MultiNotifier` fans out to
  `AlertNotifierAdapter` (policy → contact points) and the legacy
  `webhook.AlertNotifier` (per-rule `webhook_url`, no-op when empty).
- **Client**: rule form has severity + label/annotation editors
  (`KeyValueEditor`); rules list filters/badges severity; rule detail shows
  severity/labels/annotations; history shows rule name, severity, labels and
  reason; Overview firing rows show severity. New **Routing** tab
  (`ui/pages/alerts/routing/`) lists policies and edits matchers/destinations.
  `useNotificationPolicies` + create/update/delete hooks invalidate the list.
- **Migration**: `alert_routing_metadata` (seq 110) adds the rule/event columns;
  `create_notification_policies` (seq 111) adds the table. Defaults keep
  existing rows valid (`warning`, `{}`, `''`).

## Alerts Phase 3 — review fixes (2026-12-05)
- **Policy targets have referential integrity.** `PolicyService` validates
  `rule_id` against the org and rejects empty match-label values. Deleting a
  contact point or rule that a policy references returns
  `ErrContactPointInUse` / `ErrRuleInUse` (400) instead of stranding a policy.
  The policy editor can remove a missing destination and marks disabled ones.
- **Legacy webhook is firing/resolved only.** `webhook.AlertNotifier` ignores
  pending/no_data/error so a legacy consumer never receives `threshold_breach`
  for a non-firing transition.
- **Severity is visible.** `Tag` now applies `colorIndex` to the static tag
  (index 0 stays neutral), so severity/state badges are tinted. The severity
  palette is 1 success, 2 warning, 3 error, 4 info.
- **`group_by` is implemented** on rules: `auto` (metric default), `estate`,
  `device_class`, `device_id`. `MetricSource.SeriesFor` applies it; offline
  metrics gained per-device series, telemetry groups by class with the metric's
  own combine rule. Migration `alert_rule_group_by` (seq 112).
- **Realtime alert refresh.** The evaluator publishes an org event with
  `type: "alert"` (enum `ALERT`); `useAlertEvents` is mounted by the alerts page
  and invalidates rules/detail/history plus the dashboard stats. The client
  unwraps the `organizationEvent` envelope (and still accepts the old flat
  payload used by tests).
- **Routing cache.** `Router` caches enabled policies for 5s; policy writes
  invalidate the org cache immediately.
- **Wire DTOs normalize empty arrays/maps** to `[]` / `{}` (rule labels,
  annotations, history labels, policy severities and destinations).

## Alerts Phase 2 — active operation (2026-12-05)
- **Endpoints:** `GET /v1/alerts/instances` (state/rule/label/search filters,
  inactive excluded by default), `GET /v1/alerts/summary`,
  `POST /v1/alerts/rules/:id/silence`, `POST /v1/alerts/instances/:id/silence`,
  `GET /v1/alerts/silences`, `DELETE /v1/alerts/silences/:id`,
  `POST /v1/alerts/instances/:id/acknowledge`. Silences/ack use `alerts.write`;
  reads use `alerts.read`. Audit: `alert_silenced|unsilenced|acknowledged`.
- **Instance identity:** `alert.InstanceID(ruleID, labelsHash)` is
  `ruleID + "." + base64url(labelsHash)`; `ParseInstanceID` reverses it. This is
  the `:id` used by silence/acknowledge.
- **Silences** (`alert_silences`, migration seq 113) are rule-wide when
  `labels_hash=''` and instance-scoped otherwise. Expiry is enforced on read and
  on dispatch (`SilenceRepository.IsSilenced`); the evaluator skips only the
  notifier, so history/annotations/stream still record the transition.
- **Acknowledge** adds `acknowledged_at`/`acknowledged_by` to `alert_instances`.
  `Upsert` deliberately does not touch those columns; `Acknowledge` is the only
  writer, so a concurrent evaluation cannot erase an acknowledgement.
- **Client:** new **Active** tab with URL-driven `state`/`search`/`ruleId`
  filters, instance table, silence dialog, active-silences list and
  acknowledge action. Overview uses `GET /alerts/summary`. `useAlertEvents`
  invalidates rules/detail/history/instances/summary/silences.
- **GraphQL codegen fixed:** operations now live in
  `packages/API_Client/src/graphql/operations.graphql`; `codegen:graphql` runs
  graphql-codegen then `tooling/codegen/fix_graphql_index.py` (the client preset
  otherwise drops the `./graphql` re-export the app imports).

## Alerts Phase 4 — device scope, export and assignment (2026-12-05)
- **Per-device fan-out** is the `group_by: device_id` path added with Phase 3:
  telemetry already emits per-device series and offline metrics gained
  per-device series in `MetricSource.offlineByDevice`.
- **Device filters:** `GET /alerts/instances` accepts `device_class` in addition
  to the generic `label_key`/`label_value` (the Active tab uses
  `label_key=device_id`). The Active tab exposes device and device-class filters
  as URL state; the device picker searches `GET /devices?search=` server-side, so
  it is not limited to a prefetched page.
- **History export:** `GET /alerts/history/export?format=csv|json&rule_id=&limit=`
  returns a CSV attachment (default) or the JSON history. The History tab has an
  Export CSV button using the generated `getAlertsHistoryExport` and a Blob
  download.
- **Assignment:** `alert_instances` gained `assigned_to`/`assigned_at`
  (migration seq 114). `POST /alerts/instances/:id/assign` assigns to `user_id`
  (or the caller when omitted); `DELETE /alerts/instances/:id/assign` clears it.
  Audit: `alert_assigned` / `alert_unassigned`. `Upsert` never writes assignment
  (same rule as acknowledgement), so evaluation cannot erase ownership.
- **Client:** Active rows show the assignee and offer Assign to me / Unassign;
  the assignee is the current user id.

## Alerts acceptance close-out + Phase 5 (2026-12-05)
- **History** now supports `from_state`, `to_state`, `start`, `end`, `limit`,
  `offset` on both `/alerts/history` and `/alerts/rules/:id/history`, returning
  `total`/`limit`/`offset`/`has_more`. The History tab has state/time filters
  and a pager; rule detail paginates scoped history.
- **Rule detail** instances show `since`; the rule DTO exposes read-only
  `silenced_until`, `last_evaluated_at` and `state_counts`.
- **Contact points**: `GET /contact-points` returns `last_delivery_*`; the page
  shows the last/current test result inline, and each destination links to the
  routing policies that use it. The Overview shows the latest test result.
- **Rules**: the list has an Updated column; the form warns on duplicate names
  and validates webhook URLs client-side; `Rule.Validate` enforces http(s).
- **Active**: generic `labelKey`/`labelValue` filters are URL state alongside
  device/device-class; `device_id` is a first-class instance field.
- **Audit**: manual evaluate records `alert_evaluated`.
- **Phase 5**:
  - **Templates**: built-in presets in `ui/pages/alerts/templates.ts`, picked
    from the create form.
  - **Preview**: `POST /alerts/preview` evaluates a rule without persisting;
    the form shows per-series value/breached/no-data.
  - **Maintenance windows**: scheduled silences (`starts_at` in the future) are
    listed with active silences, labelled “scheduled”, and dispatch suppression
    honours the start time.

## Alerts post-first-slice — SLO, on-call escalation, PagerDuty/Opsgenie (2026-12-05)
- **SLO/burn-rate rules** are a `kind: slo` rule. The metric is an SLI
  (`command_success_rate` or `device_reporting_rate`); the rule carries
  `slo_target`, `slo_window_seconds`, `slo_short_window_seconds`,
  `slo_long_window_seconds`. The evaluator computes
  `burn = (100 - sli%) / (100 - target)` for both windows and feeds
  `min(short, long)` into the normal state machine, so pending/firing/repeat,
  silences, policies and history are unchanged. Migration seq 115. Preview
  returns two series labelled `window=short|long`.
- **On-call schedules** (`oncall_schedules`, migration seq 116) store shifts
  (user id/name/email + start/end). `CurrentShift(at)` resolves who is on call.
- **Escalation policies** (`escalation_policies`) store ordered steps with a
  relative delay, contact point IDs and/or an on-call schedule ID. Routing
  policies gain `escalation_policy_id`; the notifier starts the chain on a
  firing transition and cancels pending steps on resolve.
- **Escalation execution** (`alert_escalations`) is a DB-backed queue: step 0 is
  sent immediately, later steps are rows with `due_at`. The alert evaluation
  worker calls `Evaluator.RunEscalations` each tick; the runner sends due steps
  and marks them sent. On-call steps resolve the current shift and send email
  through `Dispatcher.SendToEmail`.
- **Endpoints** under `/v1/oncall`: schedules and escalation-policies CRUD,
  guarded by `alerts.read/write`; audit
  `oncall_schedule_*` / `escalation_policy_*`.
- **PagerDuty/Opsgenie are per-member connections behind per-organisation
  channels.** `provider_connections` (migration seq 117; OAuth columns added by
  seq 118 `provider_connection_oauth`) stores `(org_id, user_id, provider,
  label, auth_kind, secret, tokens, account, service)`. A member connects in
  Profile → Notifications.
  - **PagerDuty links the whole account through OAuth, not a routing key.**
    Scoped OAuth always needs PKCE, so `provider_oauth_states` carries the
    one-time `code_verifier` (separate from the login `oauth_states`, which has
    no org). Flow: `GET /v1/notifications/providers/pagerduty/oauth/authorize`
    (session; 307 to identity.pagerduty.com) →
    `GET /v1/notifications/providers/pagerduty/oauth/callback` (**public**;
    state identifies the member) → store tokens + account → redirect to
    `/profile/notifications/pagerduty?pagerduty=connected`. The member then
    picks a service: `GET .../pagerduty/services`, `POST .../pagerduty/service`.
    The client surface is `ui/pages/profile/pagerduty-channel-page.tsx` at route
    `/profile/notifications/pagerduty` (the same shape as the Slack page); the
    notifications tab's PagerDuty row links to it.
    Access tokens live 1 day; `ProviderService.AccessToken` refreshes and
    persists the rotated refresh token.
  - **Delivery is REST-only for PagerDuty.** An OAuth connection creates
    incidents with `POST /incidents` (Bearer token + `From: <user email>`,
    required by PagerDuty) and resolves with `PUT /incidents/{id}`; because the
    REST API has no dedup key, `pagerduty_incidents` maps the alert dedup key to
    the incident id. There is **no routing-key fallback**: `Connect` rejects
    `pagerduty` and the channel errors on a key-only connection. Opsgenie keeps
    the `GenieKey` path and is verified with `/v2/whoami` at connect time.
  - Endpoints: `GET /v1/notifications/providers` (own connections),
    `POST/DELETE /v1/notifications/providers/:provider` (Opsgenie key path;
    `POST` rejects `pagerduty`), and
    `GET .../:provider/members` (`settings.read`) for the admin picker. The
    picker only lists `Ready()` connections, so an OAuth link without a service
    is hidden until one is chosen.
  - A `pagerduty`/`opsgenie` contact point stores `config.members` (JSON user
    IDs), not a key. The channel resolves each member's connection and fans out
    one provider event per member; the dedup key includes the member ID so
    resolve closes the right incident. Test messages fall back to the contact
    point ID.
  - Config: `PAGERDUTY_OAUTH_CLIENT_ID/SECRET` enable the link; the endpoints
    (`PAGERDUTY_OAUTH_AUTHORIZE_URL`, `PAGERDUTY_OAUTH_TOKEN_URL`,
    `PAGERDUTY_API_URL`) exist for EU accounts and tests. Scopes default to
    `incidents.write services.read users.read`; `OPSGENIE_API_URL` remains for
    the key path.
  - The contact-point form renders a connected-member picker for these channels
    and hides the raw secret. Both channels have httptest fan-out coverage, and
    `vyzorix_pagerduty_oauth_test.go` covers the link, refresh, incident
    trigger/resolve and the missing-service guard.

## Static documentation site (2026-12-05)
- **Source of truth is `DOCUMENTATION/*.md`.** `npm run docs:build`
  (`tooling/docs-site/build_docs_site.mjs`) regenerates `marketing/pages/documentation/`:
  a hub, one route per doc at `/documentation/<slug>/`, the error index, and one route per
  error code at `/documentation/errors/<CODE>/`. Do not hand-edit generated HTML.
- **Publishing** is a copy of `marketing/pages/` into `Vyzorix/vyzorix.github.io` (Pages
  serves `main`). The generator also rewrites `sitemap.xml`.
- **Error docs base** is `https://vyzorix.github.io/documentation/errors`; `BuildErrorDocsURL`
  appends `/<CODE>/` (trailing slash is the canonical static route, so no redirect).
- Illustrations are DiceBear avatars using the same styles/seeds as
  `apps/VyzoriX_web/src/lib/avatar/empty-state-avatar.ts`.
