# Organizations & Multi-Tenancy

The server is multi-tenant. Every resource (devices, commands, updates, API keys) belongs to an organization. Operators are global identities that belong to one or more organizations with scoped roles.

## The model

- **User** — a person identified by email + password (or OAuth). Global across organizations.
- **Organization** — a tenant. Owns devices, updates, API keys, telemetry.
- **Membership** — links a user to an organization with a role.
- **Invitation** — the flow for joining an organization.

## Roles

Four roles, defined as a CHECK constraint in the `organization_members` table:

| Role | What they can do |
|------|-----------------|
| `super_admin` | Everything, including every delete level and member management |
| `admin` | Read and write every resource — no delete |
| `operator` | Read-only across every resource — no write or delete |
| `viewer` | Read-only on safe resources; critical and privacy-specific resources are withheld |

Delete is the organisation owner's authority: only `super_admin` holds a delete
level. `audit` and `hosted_apps` have no write level, so they stay read-only for
`admin` too. A grant can widen a role per resource and scope; the server resolves
the effective levels and the console renders them from `/v1/me/capabilities`
(`device_surfaces`).

Route authorization is action-based: every route declares the permission it
needs with `requireScope(action, scope)` (for example
`alerts.write` at `org:*`), and the evaluator resolves the caller's role plus any
resource grants. `RequireSuperAdmin` is the narrower check for the super-admin
surfaces (admin user management, device transfer, key administration).

## Organization context middleware

The `NewOrganizationContext` middleware in `internal/api/middleware/org_context.go` extracts the org ID from the request. It checks:
- URL path parameters (e.g., `/:org/graphql`)
- Query parameters
- The session's `SelectedOrganizationID`

It sets the org ID in the gin context. If no org ID is found and the middleware isn't configured to skip missing orgs, it returns 400.

## Membership middleware

`NewOrganizationMembership` verifies the authenticated user is an active member of the current organization. It takes a `MembershipChecker` that queries the `organization_members` table. If the user isn't a member or is removed, it returns 403.

## Selecting an organization

`POST /v1/auth/organizations/select` sets the `SelectedOrganizationID` on the user's session. This is how the dashboard switches between organizations.

## Invitations

Membership is **invitation-only**. Public registration and OAuth still create
*accounts*, but only accepting an invitation adds a member.

1. An admin creates an invitation: `POST /v1/invitations` with the invitee's
   email and role (guarded by `members.write`; the body's `organizationId` must
   match the resolved org or the request is refused).
2. The invitee receives an email with a tokenised link.
3. The invitee reads it with `GET /v1/invite/:token` and accepts with
   `POST /v1/invite/:token/accept` (or rejects with `/reject`).
4. A membership is created with the specified role.

Other invitation routes: `GET /v1/invitations` (created by the caller),
`DELETE /v1/invitations/:id`, `GET /v1/organizations/:id/invitations` (org list,
`members.read`), and `GET /v1/me/invitations` (pending for the caller's email).
Status is `pending` → `approved` / `rejected` / `expired`; a cleanup worker
removes expired invitations.

## Organization settings

Each org has settings stored in `organization_settings`:

- `timezone`, `dateFormat`, `weekStart`
- `theme` — the organisation's default UI theme (validated against the allowlist)
- `alertCooldownMinutes`
- `defaultThresholds` — risk, thermal, buffer, memory, CPU, storage, battery

Managed via `GET/PATCH /v1/organizations/:id/settings` and
`GET/PATCH /v1/organizations/:id/settings/thresholds`. Every write appends a
config version (see [Config Versioning](CONFIG_VERSIONING.md)).

## Device ownership

Devices have an `OrganizationID` field. A device submits an inbox request; the
member who approves it assigns the device to the organisation they are acting
in. All device queries are org-scoped — `DevicesHandler.GetDevices` filters by
the org ID from the context.

## Transfer

Devices can be transferred between organizations: `POST /v1/organizations/:id/devices/:imei/transfer`. This changes the `OrganizationID` on the device. Only super_admins can transfer.

## API key scoping

API keys are scoped to an organization. The `TenantAPIKeyAuth` middleware sets both the user ID and org ID in the context. An API key carries `action:scope` permission strings, which determine what operations it can perform within that org.
