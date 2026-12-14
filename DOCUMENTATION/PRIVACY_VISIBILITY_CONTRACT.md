# Privacy and visibility contract

Status: authoritative. Server behaviour must match this document. Anything not
listed here is not supported, and the API must not expose a toggle for it.

## Principles

1. **Visibility fails closed.** If a privacy setting or policy cannot be read,
   the protected field is hidden from everyone except the subject and, where the
   policy allows, organisation admins.
2. **Notifications fail open.** If a DND or quiet-hours lookup fails, deliver the
   notification. A missed alert is worse than a noisy one. Critical severity
   always bypasses DND.
3. **Audit events are never erased.** "Hide my actions" pseudonymises the actor
   for non-admin readers. The event, time, action and resource remain.
4. **Admins are accountable.** Admin visibility is a policy decision. Any future
   unmask path must write an access-transparency event before returning data.
5. **One vocabulary.** Member controls live in `user_settings.preferences.privacy`.
   Binding organisation rules live in `policy.Schema` and `organization_policy`.

## Member settings

Stored as JSON at `user_settings.preferences.privacy`, validated by
`internal/domain/privacy`. Unknown keys are ignored on read and preserved on
write.

| Field | Type | Meaning |
|:--|:--|:--|
| `hideIp` | bool | Do not show the member's IP in member-facing audit/session views. |
| `hideLastSeen` | bool | Do not show the member's last-seen time to other members. |
| `hideFromAudit` | bool | Pseudonymise the member as an actor in non-admin audit views. |
| `dnd` | object | Do-not-disturb window. |

`dnd`:

| Field | Type | Meaning |
|:--|:--|:--|
| `enabled` | bool | Window is active. |
| `startMinute` | int | 0–1439, local to `timezone`. |
| `endMinute` | int | 0–1439. Equal to `startMinute` means no window. |
| `days` | int[] | 0=Sunday … 6=Saturday. Empty means every day. |
| `timezone` | string | IANA zone. Empty means UTC. |

Phase 2/3 fields (not exposed until enforced): `hideActiveStatus`,
`hiddenDeviceIds`, profile-field visibility, contact/mention controls, session
and terminal privacy, location/network redaction, personal-device mode,
access-transparency notifications, data export/erasure.

## Organisation policy keys

Added to `domain/policy.Schema`; read/written through the existing
`GET/PATCH /v1/organizations/:id/policy`.

| Key | Type | Default | Meaning |
|:--|:--|:--|:--|
| `member_privacy_overrides` | bool | true | Members may hide visibility fields. False makes visibility settings admin-only. |
| `presence_visibility` | string | `everyone` | `everyone` honours member settings; `admins` restricts last seen to admins. |
| `redact_member_ips` | bool | true | Non-admin readers never see other members' IPs. |
| `honour_audit_hiding` | bool | true | Non-admin audit readers see a pseudonym when the actor hid. |
| `org_quiet_hours` | string | `""` | `HH:MM-HH:MM`, local to the org timezone. Empty disables. |
| `org_quiet_days` | string[] | `[]` | 0=Sunday … 6=Saturday. Empty means every day. |

Phase 2/3 keys: `personal_device_privacy`, `access_transparency`,
`sensitive_data_step_up`, `profile_visibility_defaults`.

## Effective rules

`subject` is the member whose data is read. `viewer` is the caller. `admin`
means organisation role `admin` or `super_admin`.

| Surface | Rule |
|:--|:--|
| Last seen (member list/get) | Visible to subject. Visible to admin. Otherwise hidden when `hideLastSeen` and `member_privacy_overrides`; hidden when `presence_visibility=admins`. |
| IP (audit list/export) | Visible to subject and admin. Otherwise hidden when `redact_member_ips` or `hideIp`. |
| Audit actor (list/export) | Visible to admin. Non-admin sees a stable pseudonym when `hideFromAudit` and `honour_audit_hiding`. |
| Notifications | Suppressed for non-critical events when in the member DND window or the org quiet window. Critical severity bypasses both. |

Pseudonym: `hidden:` + first 12 hex of SHA-256(`orgID` + `:` + `userID`). Stable
within an organisation, non-reversible, never the raw user ID.

## Enforcement points (server)

| Point | Implementation |
|:--|:--|
| Member list/get | `MemberHandler` redacts `last_seen` using the batch visibility map. |
| Audit list | `accessAuditHandler` redacts `actor_id`, `actor_email`, `ip_address`. |
| Audit export | Same redaction before CSV rows are written. |
| Notifications | Legacy `application/notification` service skips non-critical delivery during DND/quiet hours. |
| Policy | Existing policy handler; no new endpoint. |
| Member settings | `GET/PATCH /v1/me/privacy`. |

## API

`GET /v1/me/privacy`

```json
{
  "settings": { "hideIp": false, "hideLastSeen": false, "hideFromAudit": false,
                "dnd": { "enabled": false, "startMinute": 1320, "endMinute": 420, "days": [], "timezone": "UTC" } },
  "policy": { "memberPrivacyOverrides": true, "presenceVisibility": "everyone",
              "redactMemberIPs": true, "honourAuditHiding": true },
  "dndActive": false
}
```

`PATCH /v1/me/privacy` accepts `{ "settings": { … } }`. Unknown fields are
rejected. Invalid timezone, minute range, or day values are 400. When
`member_privacy_overrides` is false, changing `hideIp`, `hideLastSeen` or
`hideFromAudit` is 403; DND remains editable.

## Phase plan

- **Phase 1 (server, this change):** member visibility settings, policy keys,
  last-seen/IP/actor redaction, DND/quiet-hours enforcement, tests.
- **Phase 2 (server):** dedicated `hidden_devices` table and device privacy in
  list/detail/estate; presence surface for `hideActiveStatus`; access
  transparency events and `GET /v1/me/privacy/access`.
- **Phase 3 (client):** `Privacy & visibility` member settings, admin policy
  rendering, per-device hide controls, access-transparency viewer.

## Non-goals

- No per-field ACL editor in Phase 1.
- No silent admin unmask. Any future unmask requires an audited reason.
- No deletion of audit rows by members.
