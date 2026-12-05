# Device Management

A device is an Android phone (or emulator) running the Vyzorix agent. The server
manages enrolment, status, settings, commands, tags and deregistration.

## Enrolment: the inbox

`POST /v1/device/register` is gone. A freshly installed device submits an **inbox
request**:

```
POST /v1/device/inbox
{
  "firebaseInstallId": "...",
  "fcmToken": "...",
  "appVersion": "1.2.3",
  "deviceClass": "samsung SM-A505GN",
  "model": "SM-A505GN",
  "manufacturer": "samsung",
  "osVersion": "13"
}
```

The request appears in the organisation's inbox as `pending`. A member approves
or rejects it; approval creates the device record and returns the command
signing secret, which the device stores. Inbox endpoints:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/device/inbox` |
| `GET` | `/v1/device/inbox/:imei` |
| `PATCH` | `/v1/device/inbox/:imei` |
| `POST` | `/v1/device/inbox/:imei/ack` |
| `POST` | `/v1/device/inbox/:imei/resend` |

A second path exists for keypair enrolment: `POST /v1/device/enroll` exchanges a
one-time pairing code for a device keypair. It is public by necessity (a fresh
device has no credential yet); safety rests on the code's entropy, TTL,
single-use rule and the public rate limiter.

Lifecycle: `pending` → `registered` → `deregistered`. A deregistered device is
soft-deleted (`deletion_scheduled_at`) and the device-deletion worker removes it
after the retention window.

## Status

`GET /v1/device/:imei/status` is public and returns liveness. `online` is driven
by the WebSocket hub: a device with an active connection is online. The
authenticated detail view (`GET /v1/devices/:imei`) and
`GET /v1/devices/:imei/overview` add battery, model, OS, telemetry summary,
connection state and recent activity.

## Listing and detail

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/devices` | Paginated org device list (filters: class, status, search, tags). |
| `GET` | `/v1/devices/:imei` | One device's detail. |
| `GET` | `/v1/devices/:imei/overview` | Overview card data. |
| `GET` | `/v1/device/count` | Count for the org. |
| `GET` | `/v1/device/:imei` | Device row used by the management surface. |

All are org-scoped: the organisation context middleware resolves the org and the
membership middleware proves the caller belongs to it. Handlers read it with
`middleware.GetOrganizationID(c)`.

## Settings

Per-device settings live in `device_settings`:

- `customName` — user-assigned label.
- `location` — user-assigned location text.
- `metadata` — key/value pairs.
- `thresholds` — battery, thermal, memory, CPU, storage, risk warn/crit values
  used by the metrics views and alert previews.
- `enforceHmac` — require signed commands for this device.

| Method | Path |
|:-------|:-----|
| `GET/PATCH` | `/v1/devices/:imei/settings` |
| `GET/PATCH` | `/v1/devices/:imei/settings/thresholds` |

## Tags

Tags are free-form labels used for filtering and bulk selection:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/devices/:imei/tags` |
| `PUT` | `/v1/devices/:imei/tags` |
| `POST` | `/v1/devices/:imei/tags/:tag` |
| `DELETE` | `/v1/devices/:imei/tags/:tag` |

## Commands and runtime toggles

| Method | Path | Does |
|:-------|:-----|:-----|
| `POST` | `/v1/device/:imei/command` | Dispatch one command. |
| `GET` | `/v1/device/:imei/commands/pending` | Pending commands for the device. |
| `POST` | `/v1/devices/commands` | Bulk dispatch. |
| `POST` | `/v1/device/:imei/preset` | Run a preset. |
| `PUT/GET` | `/v1/device/:imei/docker` | Toggle/read the Docker runtime. |
| `PUT/GET` | `/v1/device/:imei/shell` | Toggle/read shell access. |

Command execution, signing and confirmation are covered in
[Command Execution](COMMAND_EXECUTION.md) and
[Device Commands & Signing](DEVICE_COMMANDS_AND_SIGNING.md).

## Deregistration, restore, transfer

- `DELETE /v1/devices/:imei` and `DELETE /v1/device/:imei` deregister a device,
  close its WebSocket connection and schedule deletion.
- `GET /v1/deregistered-devices` lists them; `POST
  /v1/deregistered-devices/:imei/restore` restores one inside the retention
  window.
- `POST /v1/organizations/:id/devices/:imei/transfer` moves a device to another
  organisation (super admin of the source plus membership of the target).

## Events

Device events are queried through the dashboard surface:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/dashboard/device/:imei/events` |
| `GET` | `/v1/dashboard/events/recent` |
| `GET` | `/v1/dashboard/events/types/:type` |
| `GET` | `/v1/dashboard/events/:id` |

They need `devices.logs.read` at `devices:*`.

## Permissions

The device surface is split by action, so a role can be given read access without
write or delete: `devices.read`, `devices.write`, `devices.delete`,
`devices.settings.read/write`, `devices.commands.read/write`,
`devices.shell.read/write`, `devices.assignment.write`, `devices.logs.read`,
`devices.logs.delete`, `devices.telemetry.read`. All are org-scoped
(`org:*`) or device-scoped (`devices:*`) as noted on each route.
