# Device Console — Requirements Map & Contract Targets

Status: **specification.** Written before implementation. Delete this file once every
requirement below is built and verified.

Scope: the device surfaces a console user touches — the estate list, the device detail
hub, and the pages that hang off a device (terminal, telemetry, apps, alerts, logs).
Device enrollment/provisioning, firmware, and USB file transfer are explicitly out of
scope here.

---

## 1. Why the device routes come first

`/devices`, `/terminal`, `/telemetry`, and `/apps` are currently empty stubs. The hooks,
generated SDK functions, and most server endpoints already exist, but nothing renders
them. The device list and device detail route are the shared context for everything
else:

```
/devices ──► /devices/$imei ──► /terminal?imei=…
                            ├─► /telemetry?imei=…
                            ├─► /apps?imei=…
                            ├─► /alerts?imei=…
                            └─► /logs?imei=…
```

Once a device can be selected and opened, terminal/telemetry/apps/alerts/logs reuse the
same device context, permission checks, and realtime invalidation.

---

## 2. What exists today

### 2.1 Routes and pages

| Route | State | Notes |
|---|---|---|
| `/devices` | **stub** | `EmptyState` only. |
| `/devices/$imei` | **missing** | No detail route at all. |
| `/terminal` | **stub** | `EmptyState` only. |
| `/telemetry` | **stub** | `EmptyState` only. |
| `/apps` | **stub** | `EmptyState` only. |
| `/alerts` | **partial** | Alert rule CRUD + evaluate; no device scope, no history surface. |
| `/logs` | **implemented** | Org-wide log viewer; no device filter. |
| `/updates` | **implemented** | Not part of this contract. |

### 2.2 Hooks that already exist

- `hooks/device/use-devices.ts` — list, detail, settings, thresholds, connection
  status, tags, disconnect, deregister, transfer.
- `hooks/commands/use-commands.ts` — history, pending, send, status, cancel, retry.
- `hooks/diagnostics/use-diagnostics.ts` — inspection + timeline.
- `hooks/telemetry/use-telemetry.ts` — history, latest, stats, export.
- `hooks/events/use-events.ts` — device events, recent events, event by id.
- `hooks/logs/use-logs.ts` — device logs; `hooks/logs/use-activity-log.ts` — org logs.
- `hooks/metrics/use-metrics.ts` — device metrics, dashboard stats, export, live store.
- `hooks/alerts/use-alerts.ts` — alert rule CRUD/evaluate.
- `hooks/deploy/*` — deploy config, secrets, credentials, identity.
- `hooks/realtime/use-realtime.ts` — device updates, telemetry, command status, org
  events, member events.

### 2.3 Stores

- `device-selector-store` — selected device + basic status/search filters.
- `command-dispatch-store` — pending command dispatch ids.
- `dashboard-store` — estate counts + recent activity.
- `metrics-realtime-store` — per-device live metric series.
- `timeline-stream-store` — live diagnostics timeline.

### 2.4 Server endpoints already implemented

Device list/detail/settings/tags/transfer/deregister, command send/history/pending/
status/cancel/retry/confirm, device logs/metrics/events/telemetry, diagnostics
inspect/timeline, alert rules/history/evaluate, deploy document/secrets/credentials,
PTY websocket + recording download, updates.

### 2.5 Gaps this contract closes

1. No device detail route or device console shell.
2. `GET /v1/devices` supports `status` in the handler but the OpenAPI annotation does
   not expose it; it has no tag/sort filter, and `DeviceListItem` has no tags.
3. No bulk command endpoint; an estate selection cannot act once.
4. No device overview aggregate; the detail page would make 6–8 calls to paint one
   screen.
5. No terminal client: no PTY websocket hook, no xterm surface, no recording list.
6. No deployed-app list contract (`currentResponse` only returns the raw document).
7. No estate telemetry summary; telemetry is per-device only.
8. Alert history is implemented but `/v1/alerts/history` is not annotated, and alert
   instances cannot be filtered by device.
9. Critical-tier terminal open checks `MFAVerifiedAt` only; a passkey-only session
   cannot open a shell.

---

## 3. Console user model

- Every request is **org-scoped**. A device must belong to the active organisation;
  the server enforces `FindByIDAndOrganization`.
- The client gates controls with `useCapabilities()` / `PermissionAction`; the server
  remains authoritative.
- Roles are a ladder (`viewer` → `operator` → `admin` → `super_admin`) plus explicit
  scoped grants. Never derive authority from a role name on the client.
- Destructive or critical actions use the existing confirmation/step-up path:
  - command dispatch may require a confirmation token (`POST /v1/devices/:imei/command/confirm`),
  - PTY open is `PTY_SESSION_OPEN` (critical tier),
  - deregister/transfer are step-up-protected (`sessions`/`destructive` policy).

### 3.1 Permission map

| Surface / action | Permission |
|---|---|
| Estate list, device detail, overview | `devices.read` |
| Device settings, thresholds, tags, security | `devices.settings.read` / `devices.settings.write` |
| Disconnect the live connection | `devices.write` |
| Deregister device | `devices.delete` |
| Transfer device between orgs | `devices.assignment.write` |
| Command history | `devices.commands.read` |
| Send / retry / cancel command | `devices.commands.write` / `devices.commands.delete` |
| Device logs, events | `devices.logs.read` |
| Metrics, telemetry, export | `devices.telemetry.read` |
| Diagnostics inspection / timeline | `devices.diagnostics.read` |
| Terminal open, recordings | `devices.shell.write` |
| Alert rules / history | `alerts.read` / `alerts.write` / `alerts.delete` |
| Apps, deploy document, secrets, credentials | `hosted_apps.read` + `device.deploy` grant |
| Updates | `updates.read` / `updates.write` / `updates.delete` |

---

## 4. Information architecture

| Route | Page | Tabs / query |
|---|---|---|
| `/devices` | `DeviceListPage` | estate table + filters |
| `/devices/$imei` | `DeviceDetailPage` | `?tab=overview\|commands\|logs\|metrics\|telemetry\|diagnostics\|apps\|settings` |
| `/terminal` | `TerminalPage` | `?imei=` optional; device picker when absent |
| `/telemetry` | `TelemetryPage` | `?imei=` optional; estate table when absent |
| `/apps` | `AppsPage` | `?imei=` optional; estate app summary when absent |
| `/alerts` | `AlertsPage` | `?imei=` optional; org-wide by default |
| `/logs` | `LogsPage` | `?imei=` optional; org-wide by default |
| `/updates` | existing | unchanged |

The device detail page owns its tab bar (the global `pageTabs` map is keyed by static
pathname and cannot describe `/devices/$imei`). Tabs are URL state, not component state,
so a link can deep-link to `?tab=commands`.

The device detail tabs render the same surfaces as the global pages where possible:
`DeviceLogsSurface`, `DeviceMetricsSurface`, `DeviceTelemetrySurface`,
`DeviceDiagnosticsSurface`, `DeviceAppsSurface`, `DeviceCommandsSurface`.

---

## 5. Requirements by page

### 5.1 Estate list — `/devices`

**Purpose:** answer “what is in my estate and what needs attention?”.

**Layout**

1. Summary strip: total / online / offline / pending, from `GET /v1/dashboard/stats`.
2. Filter bar:
   - search by IMEI / device name / model,
   - status (`online`, `offline`, `pending`, `all`),
   - tag,
   - platform / OS (client-side or server filter),
   - sort (name, last seen, status, registered),
   - page size.
3. Table (desktop) / cards (narrow):
   - name, IMEI, model + manufacturer, OS / app version,
   - status badge (online/offline/pending) + last seen,
   - tags,
   - quick actions: open, command, terminal, more.
4. Selection + bulk action bar: send command, export selection (phase 2), clear.
5. Pagination: page/limit for `/v1/devices`; show total.

**Data**

- `GET /v1/devices?page&limit&search&status&tag&sort&order`
- `GET /v1/dashboard/stats`
- Realtime: `DeviceUpdated` / `OrganizationEvent` invalidate the list and stats.

**Actions & permissions**

- Row open → `/devices/$imei`.
- Command → command surface or quick preset; `devices.commands.write`.
- Terminal → `/terminal?imei=…`; `devices.shell.write`.
- Bulk command → `POST /v1/devices/commands` (new); `devices.commands.write`.

**States**

- loading skeleton, empty (“No devices yet” + enrollment hint), error surface with
  retry, permission-empty (no `devices.read`), org paused/MFA gate handled by the
  existing `OrganisationGate`.

**Acceptance**

- [ ] Filters survive a refresh (URL search params).
- [ ] Switching org clears the selection and refetches.
- [ ] A device that goes offline updates without a reload.
- [ ] Bulk command reports per-device success/failure.
- [ ] Every action is hidden or disabled without its permission.

### 5.2 Device detail — `/devices/$imei`

**Header:** device name, IMEI, status, last seen, model/OS; actions: refresh, command,
terminal, settings, transfer, deregister. The header remains visible across tabs.

**Tabs**

#### Overview
- Identity: IMEI, name, manufacturer, model, OS, app version, build, ABI, RAM/storage.
- Connection: online, WS/FCM state, last seen, IP if provided.
- Telemetry snapshot: risk, thermal, buffer, with thresholds.
- Tags.
- Pending commands count, active alerts count.
- Recent events (last 5–10).
- Quick actions: send command, open terminal, view logs, view telemetry.

Data: `GET /v1/devices/:imei/overview` (new aggregate) or the composed calls while the
aggregate is not built.

#### Commands
- Preset command grid (`PresetCommandType`) with arguments.
- Send flow: if the server requires confirmation, call
  `POST /v1/devices/:imei/command/confirm` and retry with the token.
- Pending queue (`GET /v1/device/:imei/commands/pending`).
- History with status/time filters and pagination.
- Per-command status, cancel, retry.
- Realtime `CommandStatus` updates.
- Permissions: `devices.commands.read/write/delete`.

#### Logs
- Level filter, limit, live tail toggle, auto-scroll, export (phase 2).
- Data: `GET /v1/dashboard/device/:imei/logs`.
- Realtime: log stream or 5–10s polling.

#### Metrics
- Time range (1h/6h/24h/7d), risk/thermal/buffer charts, threshold lines.
- Export JSON/CSV (`GET /v1/dashboard/device/:imei/metrics/export`).
- Live series from `metrics-realtime-store` + `TelemetryReceived`.

#### Telemetry
- Latest entry, history table, stats (avg/min/max), raw payload viewer.
- Data: `/v1/telemetry/latest/:deviceId`, `/v1/telemetry/stats/:deviceId`,
  `/v1/telemetry/history`.
- Export (`/v1/telemetry/history/export`).

#### Diagnostics
- Inspector sections: identity, software, registration, connection, telemetry.
- Timeline with event-type filter, time range, cursor pagination.
- Data: `/v1/device/:imei/inspect`, `/v1/device/:imei/timeline`.
- Optional live inspector via realtime (phase 2).

#### Apps
- Deployed apps with custom/known marking.
- Per-app secret names and whether each is set (never values).
- Deploy credentials (list, mint, revoke).
- Current signed document (read-only) and drift indicator.
- Actions: set/remove secret, mint/revoke credential, deploy manifest (advanced,
  confirmation), open full `/apps?imei=`.
- Data: `/v1/deploy/:imei`, `/v1/deploy/:imei/document`,
  `/v1/deploy/:imei/secrets/:app`, `/v1/deploy/:imei/credentials`.
- Permission: `hosted_apps.read` + `device.deploy`.

#### Settings
- Custom name, location, metadata.
- Thresholds (`riskWarn/riskCrit/thermalWarn/thermalCrit/bufferWarn/bufferCrit`).
- Tags (add/remove/set).
- Transfer to another org (step-up `sessions`/`destructive`).
- Deregister (soft/hard; step-up + typed confirmation for hard delete).
- Disconnect device (destructive confirmation).
- Data: `/v1/devices/:imei/settings`, `/settings/thresholds`, `/tags`,
  `/organizations/:id/devices/:imei/transfer`, `DELETE /v1/devices/:imei`,
  `/v1/device/:imei/disconnect`.

**Acceptance**

- [ ] Detail page renders from one aggregate call (or a documented fallback).
- [ ] Deep link `?tab=…` opens the right tab and survives refresh.
- [ ] Offline/deleted device shows a clear surface, not a blank page.
- [ ] Every destructive action asks for confirmation and is audited.
- [ ] No secret value is ever rendered.

### 5.3 Terminal — `/terminal?imei=…`

**Purpose:** an interactive shell on one device, with recordings.

**Flow**

1. Resolve the device (picker if no `imei`).
2. Ask `POST /v1/devices/:imei/command/confirm` with `command: "PTY_SESSION_OPEN"`.
   - `confirmation_required:false` → open directly.
   - token → open the websocket with `?confirmation_token=…`.
3. Open `GET /v1/dashboard/device/:imei/terminal?confirmation_token=…` (WS upgrade).
4. If the server returns `SECURITY_RISK_UNCONFIRMED`, show the confirmation/step-up
   dialog, then retry.
5. Render xterm.js, send input, handle resize, reconnect, close.
6. Show a visible “this session is recorded” notice.

**Recordings**

- List recordings (new `GET /v1/dashboard/device/:imei/recordings`).
- Download/play a recording (`GET …/recordings/:sessionId`, `application/x-asciicast`).
- Permission `devices.shell.write`.

**Access & limits**

- Show the org's terminal policy (enabled/disabled), the caller's shell permission, and
  the critical-tier requirement. No write controls here.

**Out of scope for the first slice:** file browser/upload (no server contract yet).

**Acceptance**

- [ ] Terminal refuses to open without `devices.shell.write`.
- [ ] A passkey/TOTP step-up can satisfy the critical tier.
- [ ] Closing the tab closes the WS and the device-side session.
- [ ] Recording list is org-scoped; a recording for another org 404s.

### 5.4 Telemetry — `/telemetry?imei=…`

- No device: estate table with latest risk/thermal/buffer and a device picker.
- Device: latest cards, history chart, stats, raw payload, export.
- Time range and refresh controls.
- Realtime `TelemetryReceived` updates the latest/stats series.
- Permission `devices.telemetry.read`.
- Estate summary requires the new `GET /v1/telemetry/estate` (otherwise N+1).

### 5.5 Apps — `/apps?imei=…`

- No device: estate app summary (device picker + deployed app count / custom count).
- Device: deployed apps, custom marking, secret names/status, credentials, drift,
  signed document.
- Actions: set/remove secret, mint/revoke credential, deploy manifest (advanced).
- Permission `hosted_apps.read` + `device.deploy`.
- Requires `GET /v1/deploy/:imei/apps` and optionally `GET /v1/deploy/catalog`.

### 5.6 Alerts — `/alerts?imei=…`

- Existing rule CRUD + evaluate.
- Add an active-instances surface and org-wide history (`GET /v1/alerts/history`,
  already implemented, needs annotation).
- Device filter: phase 2 (`GET /v1/alerts/instances?deviceId=…`), because the current
  alert model labels device classes rather than device IDs.
- Device detail Overview shows the active-alert count.

### 5.7 Logs — `/logs?imei=…`

- Keep the existing org-wide viewer.
- Add a device filter/selector and deep link from the device detail Logs tab.
- No new server work: `GET /v1/dashboard/device/:imei/logs` and the existing org logs
  endpoint cover it.

---

## 6. Contract targets — server

### 6.1 Existing endpoints to wire (no server change)

| Method | Path | Used by | Permission |
|---|---|---|---|
| GET | `/v1/devices` | estate list | `devices.read` |
| GET | `/v1/devices/:imei` | detail header | `devices.read` |
| GET | `/v1/devices/:imei/status` | detail | `devices.read` |
| GET | `/v1/device/:imei/connection-status` | detail | `devices.read` |
| GET/PATCH | `/v1/devices/:imei/settings` | settings | `devices.write` |
| GET/PATCH | `/v1/devices/:imei/settings/thresholds` | settings | `devices.write` |
| GET/PUT/POST/DELETE | `/v1/devices/:imei/tags` | list/detail/settings | `devices.write` |
| POST | `/v1/organizations/:id/devices/:imei/transfer` | settings | `devices.assignment.write` |
| DELETE | `/v1/devices/:imei` | settings | `devices.delete` |
| POST | `/v1/device/:imei/disconnect` | settings | `devices.write` |
| PATCH | `/v1/device/:imei/fcm-token` | device/agent | device auth |
| POST | `/v1/device/:imei/command` | commands | `devices.commands.write` |
| GET | `/v1/dashboard/device/:imei/commands` | commands | `devices.commands.read` |
| GET | `/v1/device/:imei/commands/pending` | commands | `devices.commands.read` |
| GET | `/v1/command/:dispatchId/status` | commands | `devices.commands.read` |
| POST | `/v1/command/:dispatchId/retry` | commands | `devices.commands.write` |
| DELETE | `/v1/command/:dispatchId` | commands | `devices.commands.delete` |
| POST | `/v1/devices/:imei/command/confirm` | commands/terminal | `devices.commands.write` |
| GET | `/v1/dashboard/device/:imei/logs` | logs | `devices.logs.read` |
| GET | `/v1/dashboard/device/:imei/events` | overview/events | `devices.logs.read` |
| GET | `/v1/dashboard/device/:imei/metrics` | metrics | `devices.telemetry.read` |
| GET | `/v1/dashboard/device/:imei/metrics/export` | metrics | `devices.telemetry.read` |
| GET | `/v1/dashboard/device/:imei/telemetry` | telemetry | `devices.telemetry.read` |
| GET | `/v1/telemetry/latest/:deviceId` | telemetry | `devices.telemetry.read` |
| GET | `/v1/telemetry/stats/:deviceId` | telemetry | `devices.telemetry.read` |
| GET | `/v1/telemetry/history` | telemetry | `devices.telemetry.read` |
| GET | `/v1/telemetry/history/export` | telemetry | `devices.telemetry.read` |
| GET | `/v1/device/:imei/inspect` | diagnostics | `devices.diagnostics.read` |
| GET | `/v1/device/:imei/timeline` | diagnostics | `devices.diagnostics.read` |
| GET | `/v1/dashboard/stats` | estate summary | `devices.read` |
| GET | `/v1/dashboard/events/recent` | estate activity | `devices.logs.read` |
| GET/POST/PATCH/DELETE | `/v1/alerts/rules*` | alerts | `alerts.*` |
| GET | `/v1/alerts/rules/:id/history` | alerts | `alerts.read` |
| GET | `/v1/deploy/:imei` | apps | `device.deploy` |
| GET | `/v1/deploy/:imei/document` | apps | `device.deploy` |
| GET/POST/DELETE | `/v1/deploy/:imei/secrets/:app` | apps | `device.deploy` |
| GET/POST/DELETE | `/v1/deploy/:imei/credentials*` | apps | `device.deploy` |
| GET | `/v1/dashboard/device/:imei/terminal` | terminal | `devices.shell.write` |
| GET | `/v1/dashboard/device/:imei/recordings/:sessionId` | terminal | `devices.shell.write` |

### 6.2 New / extended endpoints

| # | Method | Path | Purpose | Request / response | Permission |
|---|---|---|---|---|---|
| 1 | GET | `/v1/devices` | extend filters | query `status`, `tag`, `sort`, `order`, `page`, `limit`, `search`; response `DeviceListResult` with `tags` on each item | `devices.read` |
| 2 | GET | `/v1/devices/:imei/overview` | one-call detail paint | `DeviceOverviewResult` | `devices.read` |
| 3 | POST | `/v1/devices/commands` | bulk command | `BulkDeviceCommandRequest` → `BulkDeviceCommandResult` | `devices.commands.write` |
| 4 | GET | `/v1/dashboard/device/:imei/recordings` | recording list | `TerminalRecordingListResult` | `devices.shell.write` |
| 5 | GET | `/v1/deploy/:imei/apps` | deployed app list | `DeviceAppListResult` | `device.deploy` |
| 6 | GET | `/v1/deploy/catalog` | known app catalog | `AppCatalogResult` | `hosted_apps.read` |
| 7 | GET | `/v1/alerts/instances` | active instances, device filter | `AlertInstanceListResult` | `alerts.read` |
| 8 | GET | `/v1/alerts/history` | annotate existing org-wide history | `AlertHistoryResult` | `alerts.read` |
| 9 | GET | `/v1/telemetry/estate` | estate latest summary | `EstateTelemetryResult` | `devices.telemetry.read` |
| 10 | GET | `/v1/devices/export` | estate CSV (phase 2) | CSV | `devices.read` |
| 11 | GET/POST/PATCH/DELETE | `/v1/device-groups*` | groups (phase 3) | `DeviceGroupListResult` | `devices.assignment.*` |

#### 6.2.1 `GET /v1/devices` extension

The handler already parses `status`; add the annotation so the generated SDK exposes
it, and add `tag`, `sort`, `order`. `DeviceListItem` gains:

```go
Tags []string `json:"tags,omitempty"`
```

The list query joins tags for the current page only (one query, not N+1). `sort` is one
of `name|last_seen|status|registered_at`; `order` is `asc|desc`.

#### 6.2.2 `GET /v1/devices/:imei/overview`

```go
type DeviceOverviewResult struct {
    Device          openapi.DeviceDetailResult   `json:"device"`
    Status          openapi.DeviceStatus         `json:"status"`
    Connection      openapi.ConnectionStatusResult `json:"connection"`
    Tags            []string                     `json:"tags"`
    Telemetry       *openapi.TelemetryHistoryEntry `json:"telemetry,omitempty"`
    Metrics         *openapi.TelemetryStatsResult  `json:"metrics,omitempty"`
    PendingCommands int                          `json:"pending_commands"`
    ActiveAlerts    int                          `json:"active_alerts"`
    RecentEvents    []openapi.DeviceEvent        `json:"recent_events"`
}
```

Sections the caller cannot read are omitted (nil) rather than denied, so a viewer still
gets the identity and connection. The endpoint is a read optimisation; each tab keeps
its own query for freshness.

#### 6.2.3 `POST /v1/devices/commands`

```go
type BulkDeviceCommandRequest struct {
    DeviceIDs        []string `json:"device_ids"`
    Command          string   `json:"command"`
    Args             []string `json:"args,omitempty"`
    ConfirmationToken string  `json:"confirmation_token,omitempty"`
}

type BulkDeviceCommandItem struct {
    IMEI       string `json:"imei"`
    DispatchID string `json:"dispatch_id,omitempty"`
    Error      string `json:"error,omitempty"`
}

type BulkDeviceCommandResult struct {
    Results []BulkDeviceCommandItem `json:"results"`
}
```

- Max 100 devices per request.
- Each device is dispatched independently; one failure does not abort the batch.
- Confirmation is evaluated per command risk profile; the client obtains a token once
  for the batch when the command is critical.
- Audit each dispatch, and one batch summary event.

#### 6.2.4 Terminal recordings

```go
type TerminalRecordingEntry struct {
    SessionID string `json:"session_id"`
    StartedAt int64  `json:"started_at"`
    EndedAt   int64  `json:"ended_at,omitempty"`
    SizeBytes int64  `json:"size_bytes"`
}

type TerminalRecordingListResult struct {
    Recordings []TerminalRecordingEntry `json:"recordings"`
}
```

The list scans the recording directory for the device (or the session index if one is
kept), newest first. The download endpoint remains unchanged (`application/x-asciicast`).

#### 6.2.5 Apps

```go
type DeviceAppEntry struct {
    Name       string `json:"name"`
    Custom     bool   `json:"custom"`
    SecretsSet int    `json:"secrets_set"`
    Drift      bool   `json:"drift,omitempty"`
}

type DeviceAppListResult struct {
    Apps []DeviceAppEntry `json:"apps"`
}

type AppCatalogEntry struct {
    Name string `json:"name"`
}

type AppCatalogResult struct {
    Apps []AppCatalogEntry `json:"apps"`
}
```

`GET /v1/deploy/:imei/apps` derives the app list from the stored config and the deploy
catalog, so the console never parses the signed document. `GET /v1/deploy/catalog`
returns the known names; the console marks anything else as custom.

#### 6.2.6 Alerts

- Annotate `GET /v1/alerts/history` so orval generates it.
- Add `GET /v1/alerts/instances`:

```go
type AlertInstanceEntry struct {
    RuleID    string            `json:"rule_id"`
    RuleName  string            `json:"rule_name"`
    State     string            `json:"state"`
    Value     float64           `json:"value"`
    Labels    map[string]string `json:"labels"`
    UpdatedAt int64             `json:"updated_at"`
}

type AlertInstanceListResult struct {
    Instances []AlertInstanceEntry `json:"instances"`
}
```

`deviceId` filtering is only possible once the alert label set carries a device id; the
first slice can filter by `rule_id` / `state` and leave device scoping to phase 2.

#### 6.2.7 Estate telemetry

```go
type EstateTelemetryEntry struct {
    DeviceID   string `json:"device_id"`
    IMEI       string `json:"imei"`
    Name       string `json:"name"`
    RiskScore  float64 `json:"risk_score"`
    ThermalTemp float64 `json:"thermal_temp"`
    BufferLevel float64 `json:"buffer_level"`
    ReceivedAt int64  `json:"received_at"`
}

type EstateTelemetryResult struct {
    Devices []EstateTelemetryEntry `json:"devices"`
}
```

One row per device, latest sample only. This is the table the `/telemetry` page shows
when no device is selected.

#### 6.2.8 Terminal critical tier and passkeys

`PTY_SESSION_OPEN` currently requires `session.MFAVerifiedAt`. A passkey-only session
never sets that field, so the terminal is unreachable even after a successful passkey
step-up. Contract target: the PTY authorizer accepts either

- `MFAVerifiedAt` (password + TOTP login), or
- a fresh action-scoped step-up proof for the terminal action (`step_up_actions`
  gains `terminal`, or the confirmation service marks the session when it issues the
  token).

The confirmation token remains single-use and short-lived.

### 6.3 CUE / DTO targets

Add to `tooling/schema/`:

- `devices.cue`: `DeviceListItem.tags`, `DeviceOverviewResult`,
  `BulkDeviceCommandRequest/Item/Result`, `EstateTelemetryEntry/Result`.
- `terminal.cue`: `TerminalRecordingEntry/ListResult`.
- `deploy.cue` (or the existing deploy schema file): `DeviceAppEntry/ListResult`,
  `AppCatalogEntry/Result`.
- `alerts.cue`: `AlertInstanceEntry/ListResult`.

Then run the standard pipeline:

```
python3 tooling/codegen/build_schemas.py
cd apps/api && swag init -g cmd/api/api_main.go --parseDependency --output ./swag
python3 tooling/codegen/build_openapi3.py
python3 tooling/codegen/build_zod.py
./node_modules/.bin/orval --config orval.config.js
python3 tooling/codegen/organize_query_hooks.py
```

### 6.4 Realtime contract

| Event | Client reaction |
|---|---|
| `DeviceUpdated` | invalidate `getDevices`, `getDeviceImei`, overview |
| `TelemetryReceived` | invalidate latest/stats/metrics; push the live series |
| `CommandStatus` | invalidate dispatch status, pending, history |
| `OrganizationEvent` | invalidate recent events, dashboard stats, device list |
| Alert transition (org event) | invalidate alert rules/instances/history |
| PTY frames | binary websocket frames, not GraphQL |

### 6.5 Audit and security

- Audit: command sent/retried/cancelled, terminal opened/closed/blocked, recording read,
  device settings changed, tags changed, transfer, deregister, secret set/removed,
  credential minted/revoked.
- Step-up: deregister (hard), transfer, destructive settings; command/PTY use the
  confirmation tier.
- Never return secret values to the console; only names and set/unset status.
- Rate limits: terminal open (tightest), command dispatch, exports.
- All queries are org-scoped; a device outside the active org is a 404.

---

## 7. Contract targets — client

### 7.1 Routes and files

```
src/routes/devices/index.tsx                 DeviceListPage
src/routes/devices/$imei.tsx                 DeviceDetailPage
src/routes/terminal/index.tsx                TerminalPage
src/routes/telemetry/index.tsx               TelemetryPage
src/routes/apps/index.tsx                    AppsPage
src/routes/alerts/index.tsx                  existing + device filter
src/routes/logs/index.tsx                    existing + device filter

src/ui/pages/devices/device-list-page.tsx
src/ui/pages/devices/device-detail-page.tsx
src/ui/pages/devices/tabs/device-overview-tab.tsx
src/ui/pages/devices/tabs/device-commands-tab.tsx
src/ui/pages/devices/tabs/device-logs-tab.tsx
src/ui/pages/devices/tabs/device-metrics-tab.tsx
src/ui/pages/devices/tabs/device-telemetry-tab.tsx
src/ui/pages/devices/tabs/device-diagnostics-tab.tsx
src/ui/pages/devices/tabs/device-apps-tab.tsx
src/ui/pages/devices/tabs/device-settings-tab.tsx
src/ui/pages/terminal/terminal-page.tsx
src/ui/pages/terminal/terminal-view.tsx
src/ui/pages/terminal/recording-list.tsx
src/ui/pages/telemetry/telemetry-page.tsx
src/ui/pages/apps/apps-page.tsx
```

### 7.2 Hooks

| Hook | Purpose |
|---|---|
| `useDeviceList(filters)` | estate list with URL-synced filters |
| `useDeviceOverview(imei)` | aggregate detail |
| `useDeviceSelection()` | selected device + org reset |
| `useBulkCommand()` | bulk dispatch + per-device results |
| `useTerminalSession(imei)` | confirm token → WS → xterm lifecycle |
| `useTerminalRecordings(imei)` | list/play recordings |
| `useDeviceApps(imei)` | deployed apps + catalog marking |
| `useEstateTelemetry()` | estate latest table |
| `useDeviceAlerts(imei)` | device/class alert instances |
| existing device/command/log/metric/telemetry/diagnostics hooks | reused by tabs |

### 7.3 Components

- `DeviceStatusBadge`, `DeviceTags`, `DeviceTable`, `DeviceCard`, `DeviceFilters`,
  `DeviceSummaryStrip`, `DeviceActionMenu`.
- `CommandGrid`, `CommandConfirmationDialog`, `PendingCommandList`,
  `CommandHistoryTable`.
- `LogStream`, `MetricChart`, `TelemetryChart`, `TimelineList`, `InspectorCard`.
- `TerminalView` (xterm), `TerminalToolbar`, `RecordingList`, `RecordingPlayer`.
- `AppList`, `AppSecretList`, `DeployCredentialList`, `DriftBadge`.
- `PermissionAction` / `PolicyAction` for every mutating control.

### 7.4 Query keys and freshness

- Use the generated `getGet…QueryKey` functions, never hand-written keys.
- The global mutation invalidation provider already covers entity details; device
  mutations that return the updated device should also `setQueryData` the detail.
- Suggested `staleTime`: list 15s, detail 10s, commands 5s, telemetry 5s, logs 5s,
  settings 30s. Realtime invalidation overrides them.

---

## 8. States and edge cases

| Case | Behaviour |
|---|---|
| No devices | Empty state with “enrol a device” hint; do not show a broken table. |
| No `devices.read` | Permission empty surface, not a 403 toast. |
| Device deleted/not in org | Detail page 404 surface with “Back to devices”. |
| Device offline | Header badge + stale timestamp; actions that need a live device show an explanation. |
| Org paused / MFA required | Existing `OrganisationGate` handles it before the page renders. |
| Command confirmation required | Confirmation dialog, token retry, clear expiry. |
| Terminal denied | `SECURITY_RISK_UNCONFIRMED` → step-up; `AUTHZ_SCOPE_FORBIDDEN` → permission surface. |
| Long lists | Cursor/page pagination; do not render unbounded tables. |
| Export | Server-side for metrics/telemetry; client-side for the current page if no endpoint. |

## 9. Non-goals (first slice)

- Device enrollment/registration UI (separate contract).
- USB/file transfer browser.
- Firmware flashing.
- Device groups (phase 3).
- Cross-organisation estate views.

## 10. Phasing

1. **Phase 1 — device routes foundation**
   `/devices` list + `/devices/$imei` shell + overview + settings + commands + logs +
   diagnostics. Add the `GET /v1/devices` filters and `DeviceOverviewResult`.
2. **Phase 2 — telemetry and metrics**
   Device metrics/telemetry tabs, estate telemetry table, export, realtime.
3. **Phase 3 — terminal**
   PTY client, confirmation/step-up, recordings list, access/limits surface.
4. **Phase 4 — apps**
   Deployed app list, catalog, secrets names, credentials, drift.
5. **Phase 5 — estate actions and alerts**
   Bulk commands, device-scoped alert instances, device groups.

## 11. Acceptance

- [ ] `/devices` lists the org's devices with search/status/tag/sort and pagination.
- [ ] `/devices/$imei` opens from the list and deep-links to any tab.
- [ ] Overview paints from one aggregate call; tabs refresh independently.
- [ ] Commands can be sent, confirmed, followed live, cancelled, and retried.
- [ ] Logs, metrics, telemetry, and diagnostics are usable per device.
- [ ] Terminal opens with confirmation, renders xterm, and lists recordings.
- [ ] Apps show deployed apps, custom marking, secret names, and credentials.
- [ ] Bulk command reports per-device results.
- [ ] Every action is permission-gated on the client and enforced by the server.
- [ ] No secret value is rendered; every destructive action is confirmed and audited.

---

## 12. Device telemetry, risk and diagnostics (v2 targets)

This section supersedes the placeholder telemetry fields (`riskScore`, `thermalTemp`,
`bufferLevel`, `audioMode`, `speakerOn`) for the device agent. The console can only
show meaningful risk tiers and alerts when the device reports the facts those
tiers are derived from.

### 12.1 Telemetry frame v2

The Android agent's `TelemetryFrame` gains the following optional fields. Every
field is best-effort: a value that cannot be read is omitted or `0` and the
availability flag is false, never fabricated.

| Group | Field | Unit | Source |
|---|---|---|---|
| CPU | `cpuPercent` | 0–100 | `/proc/stat` total-jiffies delta |
| CPU | `cpuCores` | count | `Runtime.availableProcessors()` |
| CPU | `load1` / `load5` / `load15` | load | `/proc/loadavg` |
| CPU | `procRunning` / `procTotal` | count | `/proc/loadavg` |
| Memory | `memoryUsedBytes` | bytes | `ActivityManager.MemoryInfo` |
| Memory | `memoryTotalBytes` | bytes | `ActivityManager.MemoryInfo` |
| Memory | `memoryAvailableBytes` | bytes | `ActivityManager.MemoryInfo` |
| Memory | `memoryPercent` | 0–100 | derived |
| Memory | `swapUsedBytes` / `swapTotalBytes` | bytes | `/proc/meminfo` |
| App heap | `appHeapUsedBytes` / `appHeapMaxBytes` | bytes | `Runtime` |
| App heap | `appHeapPercent` | 0–100 | derived |
| App heap | `nativeHeapUsedBytes` / `nativeHeapTotalBytes` | bytes | `Debug.getNativeHeap*` |
| GPU | `gpuPercent` | 0–100 | best-effort (`/sys/class/kgsl/kgsl-3d0/gpubusy`; otherwise unavailable) |
| GPU | `gpuAvailable` | bool | whether the platform exposed a GPU reading |
| Battery | `batteryLevel` | 0–100 | `BatteryManager` |
| Battery | `batteryCharging` | bool | `ACTION_BATTERY_CHANGED` |
| Battery | `batteryTemperatureC` | °C | `ACTION_BATTERY_CHANGED` |
| Battery | `batteryVoltageMv` | mV | `ACTION_BATTERY_CHANGED` |
| Battery | `batteryHealth` | string | `ACTION_BATTERY_CHANGED` |
| Battery | `batteryCurrentUa` | µA | `BATTERY_PROPERTY_CURRENT_NOW` |
| Network | `networkConnected` | bool | `ConnectivityManager` |
| Network | `networkTransports` | csv | `NetworkCapabilities` |
| Network | `networkValidated` | bool | `NET_CAPABILITY_VALIDATED` |
| Network | `networkRxBytes` / `networkTxBytes` | cumulative bytes | `TrafficStats` |
| Network | `networkRxBps` / `networkTxBps` | bytes/s | delta of the cumulative counters |
| Network | `networkLinkDownKbps` / `networkLinkUpKbps` | kbps | `NetworkCapabilities` / `WifiInfo` |
| Network | `networkUtilizationPercent` | 0–100 | `max(rxBps, txBps) / link speed` |
| Container | `containerRxBytes` / `containerTxBytes` | cumulative bytes | `/proc/net/dev` non-loopback aggregate |
| Container | `containerRxBps` / `containerTxBps` | bytes/s | delta |
| Container | `containerRxErrors` / `containerTxErrors` | count | `/proc/net/dev` |
| Container | `containerRxDropped` / `containerTxDropped` | count | `/proc/net/dev` |
| Risk | `riskScore` | 0–100 | **server-computed** from the fields above |
| Risk | `riskTier` | low/medium/high/critical | **server-computed** |

The container shares the app's network namespace under `proot`; “container network”
is therefore the non-loopback interface aggregate, reported separately so the
console can distinguish device-wide traffic from the workload's share.

### 12.2 Risk model (server-owned)

The device no longer owns `riskScore`. The server computes it on ingest:

| Component | Warn | Critical | Direction |
|---|---|---|---|
| CPU % | 70 | 90 | higher is worse |
| Memory % | 75 | 90 | higher is worse |
| App heap % | 80 | 95 | higher is worse |
| Battery temperature | 40 °C | 45 °C | higher is worse |
| Battery level | 20 % | 10 % | lower is worse |
| Network utilisation % | 70 | 90 | higher is worse |
| Container errors + drops | 1 | 10 | higher is worse |

`riskScore` is the maximum normalized component (0–100). Tiers: `<40 low`,
`<70 medium`, `<90 high`, `>=90 critical`. A missing reading is not a zero: it is
excluded from the max, so an unsupported GPU never raises risk.

### 12.3 Alert metrics

Add these metrics to the alert catalog. Each emits a per-device series labelled
`device_id` + `device_class`, plus an org-wide aggregate series (average or max,
documented per metric).

| Metric | Aggregation |
|---|---|
| `device_cpu_percent` | latest sample per device; estate max |
| `device_memory_percent` | latest; estate max |
| `device_app_heap_percent` | latest; estate max |
| `device_battery_percent` | latest; estate min |
| `device_battery_temp` | latest; estate max |
| `device_network_utilization_percent` | latest; estate max |
| `device_network_rx_kbps` / `device_network_tx_kbps` | latest; estate sum |
| `device_container_rx_kbps` / `device_container_tx_kbps` | latest; estate sum |
| `device_risk_score` | latest; estate max |

A rule can target one device (`labels.device_id`) or the estate aggregate.

### 12.4 Diagnostics guidance

`GET /v1/device/:imei/inspect` gains:

- `performance`: CPU, load, memory, app/native heap, GPU availability, battery,
  network, container network (the latest telemetry sample).
- `recommendations`: ordered list of `{ code, severity, title, detail, actions }`
  derived from the risk thresholds and availability:
  - `cpu_high` → “Inspect process_list and load_average; stop heavy apps.”
  - `memory_high` → “Restart the app/container; inspect process_list.”
  - `app_heap_high` → “Restart the app; capture a heap dump.”
  - `thermal_high` → “Reduce load; check battery and charging state.”
  - `battery_low` → “Charge the device.”
  - `network_drops` → “Check Wi-Fi/cellular; inspect net ifaces.”
  - `container_network_errors` → “Inspect container runtime and net ifaces.”
  - `gpu_unavailable` → “GPU metrics are unavailable on this device.”
- `actions` are the existing Android CLI commands (`process_list`, `load_average`,
  `memory_info`, `battery`, `net`, `net ifaces`, `logcat`, `container_status`) so
  the console can offer “get more data” without inventing a new API.

### 12.5 Server changes

1. Extend `domain/telemetry.TelemetryFrame` and `TelemetryEntry` with the v2
   fields and `RiskTier`.
2. Add `telemetry` columns (migration step in `groupTelemetry`):
   `cpu_percent`, `memory_percent`, `app_heap_percent`, `battery_level`,
   `battery_temp_c`, `network_rx_bps`, `network_tx_bps`,
   `network_utilization_percent`, `container_rx_bps`, `container_tx_bps`,
   `risk_tier`.
3. Compute the risk score/tier in `processTelemetry` before `Save`; keep the raw
   frame in `frame_data`.
4. Extend `TelemetryFrameDTO`, `TelemetryHistoryEntry`, `TelemetryStatsResult`,
   and the latest/history/export endpoints.
5. Add the alert metrics above to `domain/alert` and `MetricSource`; query the
   latest telemetry row per device.
6. Extend `DeviceInspectionResult` with `performance` + `recommendations` and
   compose them from the latest telemetry sample.
7. CUE/codegen: update `tooling/schema/telemetry.cue` (or the relevant files) and
   run the standard pipeline.

### 12.6 Android changes

1. Add a `DeviceMetricsCollector` in `cloud-connector` (CPU, memory, app/native
   heap, battery, network, container network, GPU best-effort) with delta state
   for rate metrics.
2. Extend `TelemetryFrame` and `TelemetryReporter.Sample` with the v2 fields.
3. Wire the collector into `DeviceTelemetrySource`; keep the existing fields for
   compatibility.
4. Unit-test the parsers with fixture files for `/proc/stat`, `/proc/meminfo`,
   `/proc/net/dev`, and the battery/network capabilities.
5. Emulator verification:
   - `scripts/install-toolchain.sh && source /workspace/toolchain/env.sh`
   - `scripts/run-emulator.sh`
   - `./gradlew :cloud-connector:test :app:connectedDebugAndroidTest -ProotfsAbi=x86_64`
   - Install the agent, let one heartbeat report, then query
     `/v1/telemetry/latest/:imei` and `/v1/device/:imei/inspect` on the server and
     confirm CPU/memory/battery/network fields and recommendations are present.
   - GPU is expected to be unavailable on the emulator; `gpuAvailable=false` and
     `gpu_unavailable` must appear, not a fabricated percentage.

### 12.7 Acceptance (v2)

- [ ] A heartbeat carries CPU, memory, app/native heap, battery, network and
      container network fields.
- [ ] The server computes and stores `riskScore`/`riskTier`; the device cannot
      raise its own tier.
- [ ] `/v1/telemetry/latest/:imei` and history return the new fields.
- [ ] Alert rules can watch the new metrics and fire on one device or the estate.
- [ ] `/v1/device/:imei/inspect` returns `performance` and actionable
      `recommendations`.
- [ ] The emulator reports real values (GPU may be unavailable) and the server
      stores them.
- [ ] No fabricated metric: unavailable readings are omitted/flagged.
