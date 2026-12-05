# Update System

The update system distributes APK builds to devices. Versions come from GitHub
releases; pushes tell selected devices to download and install one.

## Versions

A version is a row with `version`, `releaseType` (`major` / `minor` / `patch`),
`status`, `apkFilename`, `apkSize`, `sha256`, `releaseNotes`, `releasedAt` and
`isLatest`. Only one version is latest at a time.

Versions are **not** created by hand. They come from GitHub releases:

- **Webhook** — `POST /v1/updates/webhook/github` verifies
  `GITHUB_WEBHOOK_SECRET`, parses the release payload and upserts the APK assets.
  Non-release events are ignored.
- **Manual sync** — `POST /v1/updates/sync` runs the same logic on demand
  (admin only). `GET /v1/updates/sync/status` reports progress, the last sync and
  the next scheduled sync.
- `GET /v1/updates/webhook/info` reports whether the webhook is configured.

## Update pushes

`POST /v1/updates/push` (admin only) starts a push:

```json
{
  "version": "1.4.0",
  "installType": "immediate",
  "deviceIds": ["356938035643809"],
  "scheduledAt": 1765000000000
}
```

`installType` is `immediate` or `scheduled`; `scheduledAt` is required for a
scheduled push and ignored otherwise. The service creates the push record and
enqueues a command to each device to download and install the APK.

Push status moves `in_progress` → `completed` / `failed` / `cancelled`.
`POST /v1/updates/history/:pushId/cancel` cancels a pending push.

## Device status

Devices report back through the public `POST /v1/updates/device-status`
(HMAC-authenticated). The report records per-device progress: `pending`,
`downloading`, `installing`, `completed`, `failed`, with an error when it fails.
`GET /v1/updates/status` returns the latest version, the calling device's status
and the sync state.

## REST surface

All `/v1/updates/*` routes require organisation context; the device-status and
webhook routes authenticate themselves.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/updates/status` | Latest version, device status, sync state. |
| `GET` | `/v1/updates/versions` | Paginated version list. |
| `GET` | `/v1/updates/changelog` | Release notes by version. |
| `GET` | `/v1/updates/export` | Version list export. |
| `POST` | `/v1/updates/push` | Start a push (admin). |
| `GET` | `/v1/updates/history` | Push history. |
| `GET` | `/v1/updates/history/:pushId` | One push, per-device results. |
| `POST` | `/v1/updates/history/:pushId/cancel` | Cancel a push. |
| `POST` | `/v1/updates/sync` | Sync from GitHub (admin). |
| `GET` | `/v1/updates/sync/status` | Sync progress. |
| `POST` | `/v1/updates/webhook/github` | GitHub release webhook. |
| `GET` | `/v1/updates/webhook/info` | Webhook configuration. |
| `POST` | `/v1/updates/device-status` | Device progress report. |

## Public updater surface

The device app does not need an org session for the download path:

| Method | Path |
|:-------|:-----|
| `GET` | `/v1/version`, `/v1/changelog` |
| `GET` | `/v1/check-update` |
| `POST` | `/v1/download-progress`, `GET /v1/download-progress/:deviceId` |
| `GET/HEAD` | `/v1/apk/*name`, `/bin/*name` |

The same routes are also mounted under `/api/v1/...` for clients built against
the older base path.

## Audit

`update_pushed`, `update_cancelled`, `update_sync_started` and
`update_sync_failed` are written to `audit_logs`.
