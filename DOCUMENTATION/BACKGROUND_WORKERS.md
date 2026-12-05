# Background Workers

The server runs several background workers that handle periodic tasks. They are
registered with the [service lifecycle registry](SERVICE_LIFECYCLE.md), start at
boot in dependency order, and stop in reverse order on shutdown.

Every worker takes the server lock (`serverlock.Service`) and only runs its tick
when it holds the lock, so a multi-instance deployment does not double-run
cleanup or evaluation.

## Registered services

`cmd/api/api_main.go` registers these with `lifecycleManager.Register`:

| Name | Interval | Does |
|:-----|:---------|:-----|
| `device-deletion` | 1h | Permanently deletes deregistered devices whose retention date has passed. |
| `invite-cleanup` | 10m | Removes expired organisation invitations. |
| `sa-expiry-sweep` | 1h | Expires service-account tokens past their `expires_at`. |
| `sa-leak-scan` | 24h | Scans for service-account tokens that appear to have leaked. |
| `retention` | 1h | Applies each organisation's retention policy to telemetry, device logs and audit logs. |
| `usage-stats` | 6h | Records a periodic self-telemetry snapshot (entity counts, feature toggles). |
| `pty-expiry` | short | Closes abandoned terminal (PTY) sessions. |
| `alert-evaluation` | `ALERT_EVAL_INTERVAL_SECONDS` (60s) | Evaluates enabled alert rules and advances due escalation steps. See [Alerting](ALERTING.md). |
| `fcm-retry` | 30s | Retries failed FCM pushes for commands that could not be delivered. |

The command outbox is not registered with the lifecycle manager: the command
wiring starts it directly (`outbox.Start()`). It polls for pending commands,
retries delivery with exponential backoff, and stops with the server.

## What each one protects

- **Device deletion / invite cleanup / PTY expiry** keep tables bounded and close
  sessions nobody is using.
- **Service-account expiry and leak scan** bound the lifetime of non-human
  credentials. A leaked token is caught by the scan instead of living until the
  next manual rotation.
- **Retention** is per organisation: each org's policy decides how long telemetry,
  device logs and audit logs are kept. One log line per org per run reports the
  rows removed.
- **Usage stats** feeds the usage page and the instance dashboard without
  querying the hot tables on every request.
- **Alert evaluation** is the only worker that can page a human, so it holds the
  lock and jitters its first tick to avoid a thundering herd.

## Worker lifecycle

Workers implement the lifecycle `BackgroundService` contract (`Start`, `Stop`)
and use the stop/done channel pattern:

```go
type Worker struct {
    stopCh chan struct{}
    doneCh chan struct{}
}

func (w *Worker) Start() { go w.run() }

func (w *Worker) Stop() {
    close(w.stopCh)
    <-w.doneCh
}
```

`Manager.StartAll` starts dependencies first (`invite-cleanup` declares a
dependency on `device-deletion`, for example). `StopAll` walks the reverse order,
so a worker that reads another's output is stopped first. The stop is
synchronous: it blocks until the goroutine finishes its current iteration, which
prevents a half-written cleanup during shutdown.

`Manager.Health()` reports a boolean per service. `GET /healthz` (protected by
the server access token) returns the map and answers `503` with `status:
degraded` when any worker is unhealthy; `/health` stays a public, minimal check.
