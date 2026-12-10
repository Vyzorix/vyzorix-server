# Hosted apps surface — requirements and contract

**Status:** proposed, v1 decisions locked. No implementation yet on the server or
console; the device already has the supervisor, the `APP_START`/`APP_STOP`/
`APP_RESTART` executors and the signed command plane.
**Contract version:** 1.
**Related:** [App Runtime](APP_RUNTIME.md), [App Exposure](APP_EXPOSURE.md),
[Deploy Pipeline](DEPLOY_PIPELINE.md), [Commands and Signing](DEVICE_COMMANDS_AND_SIGNING.md),
[Telemetry & Events](TELEMETRY_AND_EVENTS.md).

This document answers one question: **what does it take for a self-hosted app to
appear in the console, show its state, logs and event timeline, and be controlled
from there?** It maps the requirements onto the three targets that must change —
the Android app APIs, the server, and the console — and then fixes the contract
between them.

## v1 decisions (locked)

1. **Device-side redaction is mandatory.** App logs and app event text are
   redacted on the device before they cross the wire. The console never receives
   raw app output. Redaction includes the server redactor's pattern families plus
   **high-entropy detection**.
2. **v1 includes the full app event timeline.** Start, stop, restart, exit, crash,
   backoff, recovery, failure, expose and unexpose are events with timestamps,
   actors and outcomes.
3. **v1 includes full control, including expose/unexpose.** The console can start,
   stop, restart, expose and unexpose an app. **Expose always requires step-up.**
   Exposure tokens are shown once and never stored.
4. **The console edits app environment variables**, plain and secret, like a
   hosting provider. The values are applied through the signed config, not by
   editing the device behind the server's back.
5. **v1 is per device, not per estate.** There is no cross-device app list. The
   canonical surface is one device's Apps tab; `/app/apps` is a device-scoped view.
6. **Retention defaults are agreed:** 500 events per app on the device, 1000 per
   app on the server, 30 days on both.
7. **High-entropy thresholds are agreed:** length ≥ 24, Shannon entropy ≥ 4.0
   bits/char, two character classes, with UUID/digest exclusions. The values live
   in the shared redaction spec.
8. **Env apply mode is a per-app setting:** `restart` (default) restarts the app
   after an env change; `save_only` applies the config and leaves the restart to
   the user.
9. **Env step-up mode is a per-app setting:** `always` requires step-up for every
   env write; `deploy_policy` follows the deployment's deploy risk policy
   (default).
10. **Manifest is the base; a console override wins.** Overrides are merged into
    every compiled config, so a later CLI deploy does not silently drop them.

---

## 1. Scope

### In scope

- Listing the apps a device is **supposed** to run, from the signed config.
- Listing the apps a device is **actually** running, from the supervisor.
- Per-app state: running, stopped, backing off, failed; last start, restart count,
  last exit.
- Per-app logs: the supervisor's bounded, **redacted** tail.
- Per-app event timeline: lifecycle and control events, newest first.
- Per-app control: start, stop, restart, expose, unexpose.
- Exposure facts: mode, bind, address and whether a token is required.
- Per-app environment settings: plain values and secret values, edited from the
  console and applied through the signed config.
- Drift between the desired artifact set and what the device reports installed.

### Out of scope (v1)

- Creating, deleting or deploying apps from this surface, and editing the
  manifest, command, artifacts or app set. That is the deploy path
  (`vyzorix.toml` → signed config → `device.deploy`), and it must stay separate:
  the permission that lets a user **see** an app must not let them **install** one.
  Environment editing is the deliberate exception: it changes values, not the app
  set, and it still goes through the signed config.
- Cross-device or estate-wide app aggregation. Deferred.
- Streaming logs in real time over a new socket. v1 returns a bounded tail on
  request, with an explicit truncation flag.
- Raw, unredacted app logs through the console. Terminal users with
  `devices.shell.*` can still read the on-disk log; the console path cannot.
- Per-app resource limits, autoscaling, health probes or process supervision
  beyond what the supervisor already does.
- App-level authentication or per-path authorization. That is the app's job.

---

## 2. Vocabulary

| Term | Meaning |
|:--|:--|
| **Desired app** | An app declared in the device's current signed config. The server owns this set. |
| **Observed app** | An app the device's supervisor reports, with its live state. The device owns this set. |
| **App view** | One app as the console sees it: desired facts, observed facts, exposure, drift, timeline summary and allowed actions. |
| **Supervisor** | The C process inside the container that starts, watches and logs apps. |
| **App state** | `running`, `stopped`, `backoff`, `failed`, or `unknown`. |
| **Exposure** | Whether an app's port is reachable, on which bind, and whether a token is required. |
| **Expose token** | A secret minted on the device for a `lan` exposure. Shown once, never stored. |
| **Observation** | One snapshot of observed apps, with an `observedAt` timestamp. |
| **Stale** | An observation older than the staleness window, or one taken while the device was offline. |
| **Drift** | A difference between the desired artifact set and the installed artifact set. |
| **App event** | One immutable lifecycle or control fact: started, crashed, exposed, and so on. |
| **Timeline** | The ordered set of app events for one app, newest first. |
| **Redaction** | Replacing secret values, secret-shaped spans and high-entropy tokens in app text before it leaves the device. |
| **Env override** | A plain environment value set from the console, stored server-side and merged into the next signed config. It wins over the manifest's `[app.env]`. |
| **Secret env** | An environment value stored in the encrypted device secret store and written to the app's `.env`; never returned. |
| **Step-up** | A fresh proof of possession required before a high-risk action such as expose. |

An app is keyed by its **manifest name** (for example `vfd`). The name is stable
across deploys; the directory is derived (`/home/apps/<name>`) and is not a key.

---

## 3. Requirements map

### 3.1 Android app APIs

| ID | Requirement |
|:--|:--|
| A1 | The supervisor exposes a `status` read that returns every registry app with its live state, start time, restart count, last exit and next retry time. |
| A2 | The supervisor's `logs` read accepts a line or byte cap, reports whether the tail was truncated, and **redacts** the output before returning it. |
| A3 | The supervisor exposes an `events` read returning the bounded app event timeline. |
| A4 | The supervisor exposes `expose` and `unexpose` control, including the `lan` token rule. |
| A5 | The device registers `APP_LIST` as a low-risk, read-only command that returns the `status` snapshot as JSON. |
| A6 | The device registers `APP_LOGS` as a low-risk, read-only command with `{app, lines}` args, returning the redacted log tail as JSON. |
| A7 | The device registers `APP_EVENTS` as a low-risk, read-only command with `{app, limit, before?}` args. |
| A8 | The device registers `APP_START`, `APP_STOP` and `APP_RESTART` as medium-risk control commands. |
| A9 | The device registers `APP_EXPOSE` as a high-risk control command and `APP_UNEXPOSE` as medium-risk. |
| A10 | The device redacts exact secret values from the app's `.env`, the server redactor's pattern families, and **high-entropy tokens** in logs, event detail and control result text. If redaction cannot run, the read fails closed. |
| A11 | The device reports observed app state and new app events on the telemetry heartbeat, so the server has a live timeline between on-demand reads. |
| A12 | Every executor reports a structured failure when the supervisor is unreachable, the app is unknown, the op is refused or redaction fails. Never a silent success. |
| A13 | App names are validated against the manifest name rule before they reach the supervisor. No shell interpolation, no path construction from user input. |
| A14 | The device remains the only executor. The server never runs an app command itself. |
| A15 | The supervisor's `env` read returns non-secret env keys and values and secret **names**, never secret values. `APP_ENV` exposes the same read to the command plane. |
| A16 | The device applies plain env from the signed config and secret env from the encrypted `.env`. When the effective env-apply mode is `restart`, it restarts the app whose env changed; when it is `save_only`, it applies and leaves the restart to the user. |
| A17 | The device redactor and the server redactor share one spec and one golden corpus, so the two implementations cannot drift. |

### 3.2 Server

| ID | Requirement |
|:--|:--|
| S1 | Parse the desired app set from the stored signed config (`device_deploy_configs.document`) without re-signing or re-rendering it. |
| S2 | Store the last observed app snapshot per device, with `observed_at`, `config_version` and a `stale` verdict. |
| S3 | Store app events per device and app, deduplicated by `(device_id, event_id)`. |
| S4 | Expose `GET /v1/devices/:imei/apps` returning app views (desired + observed + exposure + drift). |
| S5 | Expose `GET /v1/devices/:imei/apps/:name` for one app view. |
| S6 | Expose `GET /v1/devices/:imei/apps/:name/logs?lines=` that dispatches `APP_LOGS`, waits briefly, and returns the redacted tail or `202` with a dispatch id. |
| S7 | Expose `GET /v1/devices/:imei/apps/:name/events?limit=&before=` returning the timeline. |
| S8 | Expose `POST /v1/devices/:imei/apps/:name/start`, `/stop` and `/restart` that dispatch the matching signed command through the existing command plane. |
| S9 | Expose `POST /v1/devices/:imei/apps/:name/expose` and `/unexpose`; return the expose token once and never persist it. |
| S10 | Expose `POST /v1/devices/:imei/apps/refresh` that dispatches `APP_LIST` and returns the new snapshot or `202`. |
| S11 | Gate reads and timeline on `hosted_apps.read` and controls on a new `hosted_apps.write`; keep `device.deploy` separate. |
| S12 | Apply the existing risk gate to control. Expose is high risk and **always requires step-up**. |
| S13 | Audit every control action and explicit refresh, with actor, device, app, action and result; never audit the expose token or env values. |
| S14 | Map device failures onto the existing structured error codes; do not invent a parallel error system. |
| S15 | Push app-state and app-event updates to subscribed consoles when a telemetry snapshot arrives. |
| S16 | Return `unknown`, never `healthy`, when the device has not reported state. |
| S17 | Keep the surface per device. No `GET /v1/apps` and no cross-device aggregation in v1. |
| S18 | Honour the caller's `table_page_size` preference for the per-device app list and event timeline. |
| S19 | Store per-app plain env overrides and expose read/write endpoints for them. |
| S20 | Retain the base compiled config, merge env overrides into every effective config, and keep secret env in the existing encrypted secret store. |
| S21 | Gate env reads on `hosted_apps.read` and env writes on `device.deploy`; the two answer different questions. |
| S22 | Saving env creates a new signed config version, stores it, delivers it, and honours the app's `envApplyMode`: `restart` or `save_only`. |
| S26 | Store per-app `envApplyMode` (`restart`/`save_only`) and `envStepUpMode` (`always`/`deploy_policy`), with read/write endpoints. |
| S27 | Apply `envStepUpMode` to the env write risk gate; `always` requires step-up regardless of deploy policy. |
| S23 | Never return a secret env value. Refuse a plain value that is secret-shaped with `config_carries_secret`. |
| S24 | Audit env changes with keys and secret flags, never values. |
| S25 | The server redactor gains high-entropy detection and the shared spec/golden corpus, so device and server agree. |

### 3.3 Console

| ID | Requirement |
|:--|:--|
| C1 | Replace the `/app/apps` placeholder with a **device-scoped** app view (`?imei=…`); without a device, show a device picker, not an estate list. |
| C2 | Replace the device Apps tab placeholder with the device's app list. |
| C3 | Show, per app: name, state, autostart, exposure, last start, restart count, drift and staleness. |
| C4 | Provide Start, Stop and Restart actions, gated by `hosted_apps.write` and the risk/confirmation flow. |
| C5 | Provide Expose and Unexpose actions; expose always goes through step-up; show the token once with a copy action and a warning. |
| C6 | Provide a log panel with a line count, refresh, copy and download; show truncation and redaction notices, including high-entropy redactions. |
| C7 | Provide the full event timeline for each app, with type, time, actor, outcome and detail. |
| C8 | Show a detail view: command, directory, env **keys**, secret **names**, artifacts and digests. Never values. |
| C9 | Provide clear empty and error states: no config, device offline, supervisor unreachable, app not found, unknown state, redaction failure. |
| C10 | Deep-link a device app (`/app/apps?imei=…&app=…`) and a device tab (`/app/devices/:imei?tab=apps`). |
| C11 | Subscribe to live app-state and app-event updates, with polling as the fallback. |
| C12 | Honour the per-page preference in the app list and the timeline. |
| C13 | Never request or display raw app logs. The console only has the redacted path. |
| C14 | Provide an env editor with plain and secret values. Secret values are write-only and masked; plain secret-shaped values are refused with a hint to mark them secret. |
| C15 | Saving env shows the new config version and whether the device applied it; when `envApplyMode` is `save_only`, it shows a pending restart and a Restart action. |
| C16 | Show each env var's source (`manifest`, `override`, `secret`) and validation errors. |
| C17 | Show the expose step-up challenge and retry with the proof; never persist the token. |
| C18 | Show a redaction count/notice on logs and event detail, including high-entropy matches. |
| C19 | In Apps settings, offer both env options per app: apply mode (`restart` / `save_only`) and step-up mode (`always` / `deploy_policy`). |

---

## 4. Contract — the three wire surfaces

There are three surfaces, and they must not be merged:

1. **Supervisor control** — inside the container, between the device connector and
   the supervisor. Unix socket, framed JSON.
2. **Device command** — server → device, signed. The existing command plane.
3. **Server REST/WS** — console → server. Cookie or API key, org-scoped.

The server never speaks the supervisor protocol directly. The device connector is
the only bridge.

---

## 5. Supervisor control contract

The supervisor keeps the existing framed shape:

```
[4B length][1B type][payload]
request : {"op": "...", ...}
reply   : {"ok": true, "result": ...} | {"ok": false, "error": "..."}
```

### 5.1 `status` — the runtime snapshot

`list` remains the registry dump. `status` is the runtime snapshot the console
needs. It is additive and read-only.

Request:

```json
{ "op": "status" }
```

Reply result:

```json
{
  "observedAt": 1767312000000,
  "supervisor": { "reachable": true, "version": "1", "redactionSpecVersion": 1 },
  "apps": [
    {
      "name": "vfd",
      "state": "running",
      "pid": 1234,
      "startedAt": 1767311000000,
      "restarts": 0,
      "lastExit": null,
      "nextStartAt": null,
      "port": 3000,
      "autostart": true,
      "exposure": {
        "mode": "loopback",
        "bind": "127.0.0.1",
        "address": "",
        "tokenRequired": false
      }
    }
  ]
}
```

Rules:

- `state` is one of `running`, `stopped`, `backoff`, `failed`. An app in the
  registry with no live process is `stopped`; an app waiting out backoff is
  `backoff`; an app that exceeded the failure cap is `failed`.
- `pid` is diagnostic only. The console must not present it as an identity.
- `startedAt` is wall-clock milliseconds. The supervisor's internal monotonic
  clock is not a wire value; the device derives the wall-clock instant at
  observation time (or the supervisor records it when it spawns).
- `restarts` counts restarts since the last explicit start, not since boot.
- `lastExit` is `{"kind":"exited|signaled","code":0,"at":176…}` or null.
- `exposure.address` is empty unless a proxy is listening.
- An app that the supervisor cannot inspect is omitted rather than reported as
  healthy.

### 5.2 `logs` — capped, truncated and redacted

Request:

```json
{ "op": "logs", "name": "vfd", "lines": 200 }
```

Reply result:

```json
{
  "app": "vfd",
  "lines": 200,
  "truncated": false,
  "redacted": true,
  "redactions": 2,
  "output": "…"
}
```

Rules:

- The supervisor keeps its existing 64 KiB tail cap. `lines` is a further cap; the
  smaller of the two wins.
- `truncated` is true when either cap removed bytes.
- `redacted` is always true on a successful read. `redactions` is the number of
  spans replaced.
- **Redaction is mandatory and fail-closed.** If the redactor cannot load the
  app's secret set or fails for any reason, the reply is
  `{"ok":false,"error":"redaction_failed"}`. Raw output is never returned as a
  fallback.
- A missing log is an empty output with `truncated: false`, not an error.
- The on-disk log is never rewritten. Redaction happens on the read path, so the
  app's own log remains intact for terminal users with shell access.

### 5.3 `events` — the timeline

Request:

```json
{ "op": "events", "name": "vfd", "limit": 50, "before": "evt_…" }
```

Reply result:

```json
{
  "app": "vfd",
  "events": [
    {
      "id": "evt_01J…",
      "app": "vfd",
      "type": "app.crashed",
      "at": 1767312000000,
      "actor": "supervisor",
      "pid": 1234,
      "exit": { "kind": "signaled", "code": 9 },
      "nextStartAt": 1767312010000,
      "detail": "exited after 3s; restart in 1s"
    }
  ],
  "nextBefore": "evt_01J…",
  "truncated": false
}
```

Rules:

- Events are newest first. `limit` is clamped to `1..200`, default `50`.
- `before` is an event id cursor; omit it for the newest page.
- `truncated` is true when the requested page was clipped by the retention bound.
- Event `detail` is redacted with the same rules as logs.
- The supervisor keeps a bounded ring in memory and a bounded JSONL file on disk
  (see §8.3). A restart reloads the file.

### 5.4 `expose` and `unexpose` — full control

Request:

```json
{ "op": "expose", "name": "vfd", "bind": "lan" }
```

Reply result:

```json
{
  "app": "vfd",
  "mode": "lan",
  "bind": "0.0.0.0",
  "address": "http://192.168.1.20:3000",
  "tokenRequired": true,
  "token": "…"
}
```

Rules:

- `bind` is `loopback` or `lan`. `loopback` is the default.
- `lan` requires a token. The supervisor mints it when one is not supplied; the
  token is returned **once** in the reply.
- `loopback` returns `tokenRequired: false` and no token.
- A non-loopback bind without a token is refused (`expose_token_required`), never
  bound unauthenticated.
- `unexpose` request:

```json
{ "op": "unexpose", "name": "vfd" }
```

Reply result:

```json
{ "app": "vfd", "address": "" }
```

- Exposure state survives a supervisor restart (the existing metadata store).
- The token is never written to the event timeline, the app log, telemetry or the
  supervisor's own logs.

### 5.5 Redaction rules

The redactor runs inside the supervisor, because the supervisor already reads the
app's `.env` at start and is the only component that knows the exact secret
values. Its pattern families mirror the server's reference redactor
(`internal/infrastructure/redaction`), and both implementations add the same
high-entropy pass.

Three passes, in order:

1. **Exact values.** Every value in the app's `.env` whose key is a declared
   secret, and every value whose key is secret-shaped (`*_KEY`, `*_TOKEN`,
   `*_SECRET`, `*_PASSWORD`, `*_DSN`, `*_URL` with embedded credentials), is
   replaced with `[REDACTED:<KEY>]`. Longer values are replaced before shorter
   ones, so a secret that contains another secret is fully masked.
2. **Patterns.** The server redactor's families are applied, with the same
   markers:
   - private-key PEM blocks → `[PRIVATE_KEY_REDACTED]`
   - database and connection strings, and URL credentials →
     `[DB_CONNECTION_REDACTED]`
   - JWTs → `[JWT_REDACTED]`
   - provider token formats (Stripe, GitHub, GitLab, Slack, Google, AWS,
     OpenAI/Anthropic, SendGrid, Twilio, npm, DigitalOcean, Shopify, Telegram,
     Doppler) → `[REDACTED]`
   - `Authorization:`/`X-Api-Key` headers and bare `Bearer`/`Basic` → `[REDACTED]`
   - `password=`, `token=`, `secret=`, `api_key=` and the other key/value
     credential names → `[REDACTED]`
   - email addresses → `[EMAIL_REDACTED]`
3. **High entropy.** A candidate token is redacted when **all** of these hold:
   - length ≥ 24 characters;
   - alphabet is base64, base64url or hex;
   - Shannon entropy ≥ 4.0 bits per character;
   - at least two character classes (lower/upper/digit, or hex letter+digit).

   It is replaced with `[HIGH_ENTROPY_REDACTED]`. The pass excludes UUIDs,
   40/64-character hex digests in a digest context (`sha256`, `digest`,
   `checksum`), and the redaction markers themselves, so ordinary IDs and
   artifact digests stay readable.

The threshold, alphabets and family list live in **one shared spec** and **one
golden corpus**, not in two codebases. The server redactor is the reference
implementation; the device must pass the same vectors, and a test fails if the
two outputs differ for the corpus.

Rules:

- Redaction preserves line structure. Only the secret span is replaced, not the
  whole line, so a log remains diagnosable.
- Redaction never invents content and never reorders lines.
- A failed redaction is a failed read. The supervisor does not return the raw
  text.
- The redactor applies to `logs`, `events` detail, and any supervisor text that
  becomes a command result. It does not apply to `status` numeric fields.
- `logs` and `events` report `redacted` and `redactions`; the count includes
  high-entropy matches.

---

## 6. Device command contract

All commands use the existing signed `CommandFrame`:

```json
{
  "type": "APP_START",
  "command": "APP_START",
  "dispatchId": "…",
  "nonce": "…",
  "timestamp": 1767312000000,
  "signature": "…",
  "args": { "app": "vfd" }
}
```

The device verifies the signature before executing. An unknown command type is
reported failed, never ignored.

### 6.1 Command catalogue

| Command | Args | Risk | Result |
|:--|:--|:--|:--|
| `APP_LIST` | `{}` | low | `{"observedAt":…,"supervisor":{…},"apps":[…]}` |
| `APP_LOGS` | `{"app":"vfd","lines":200}` | low | `{"app":"vfd","lines":200,"truncated":false,"redacted":true,"redactions":0,"output":"…"}` |
| `APP_EVENTS` | `{"app":"vfd","limit":50,"before":"evt_…"}` | low | `{"app":"vfd","events":[…],"nextBefore":"evt_…","truncated":false}` |
| `APP_ENV` | `{"app":"vfd"}` | low | `{"app":"vfd","vars":[{"key":"TZ","value":"Europe/London","secret":false},{"key":"API_KEY","secret":true}],"redacted":true}` |
| `APP_START` | `{"app":"vfd"}` | medium | `{"app":"vfd","state":"running","changed":true}` |
| `APP_STOP` | `{"app":"vfd"}` | medium | `{"app":"vfd","state":"stopped","changed":true}` |
| `APP_RESTART` | `{"app":"vfd"}` | medium | `{"app":"vfd","state":"running","changed":true}` |
| `APP_EXPOSE` | `{"app":"vfd","bind":"lan"}` | high | `{"app":"vfd","mode":"lan","bind":"0.0.0.0","address":"…","tokenRequired":true,"token":"…"}` |
| `APP_UNEXPOSE` | `{"app":"vfd"}` | medium | `{"app":"vfd","address":""}` |

`app` and `name` are accepted as aliases for the app name, as `APP_START` already
does. A missing name is a failure.

### 6.2 Result rules

- A command that ran returns `success: true` and the JSON result above.
- A command that could not run returns `success: false` with one of the errors in
  §6.3. It never returns success with an error string in the output.
- `APP_LOGS`, `APP_EVENTS`, `APP_ENV` and `APP_LIST` are reads. They are safe to
  retry.
- `APP_ENV` never returns a secret value. A secret var is `{"key":"…","secret":true}`
  with no `value` field, whatever the supervisor knows. The device redacts the
  value even if the supervisor's env read somehow includes it.
- `APP_START` on an already-running app is idempotent and returns
  `changed: false`. `APP_STOP` on a stopped app is idempotent and returns
  `changed: false`.
- `APP_RESTART` is `APP_STOP` then `APP_START` in the supervisor; the result is
  the final state.
- `APP_EXPOSE` is **sensitive**. Its result carries the token. The server must
  treat the token as one-time data (see §7.5).
- The existing text results (`started`, `stopped`, `restarted`) are replaced by
  the JSON shapes above. During the transition the server accepts either and
  normalises before storing; the console only ever sees the JSON shape.
- A command result carries at most 64 KiB of output. `APP_LOGS` truncates to that
  bound and sets `truncated: true`; it never silently drops the tail without
  saying so.

### 6.3 Device error taxonomy

| Error | Meaning |
|:--|:--|
| `app_runtime_unreachable` | The supervisor socket is missing or refused the connection. |
| `app_not_found` | No app with that name in the registry. |
| `app_name_invalid` | The name does not match the manifest name rule. |
| `app_start_failed` | The supervisor refused the start (spawn failed). |
| `app_stop_failed` | The supervisor refused the stop. |
| `app_restart_failed` | The restart failed. |
| `app_logs_unavailable` | The log path could not be read. |
| `redaction_failed` | The redactor could not run, so no output is returned. |
| `app_events_unavailable` | The event store could not be read. |
| `app_env_unavailable` | The app's env could not be read. |
| `env_key_invalid` | The key does not match `^[A-Z_][A-Z0-9_]*$` or is too long. |
| `env_value_too_large` | The value exceeds the env value limit. |
| `env_secret_write_failed` | The device could not store or unwrap a secret env value. |
| `app_state_unavailable` | The status op is not supported by this supervisor build. |
| `app_expose_failed` | The proxy could not be started. |
| `app_unexpose_failed` | The proxy could not be stopped. |
| `expose_token_required` | A non-loopback bind was requested without a token. |
| `expose_bind_invalid` | The bind is not `loopback` or `lan`. |

The server maps these into `details.reason` on the existing structured errors. It
does not create a second error enum.

### 6.4 Telemetry extension

The telemetry frame already carries `configVersion` and `appDigests`. Add two
optional fields:

```json
{
  "type": "telemetry",
  "apps": [
    { "name": "vfd", "state": "running", "startedAt": 1767311000000, "restarts": 0 }
  ],
  "appsObservedAt": 1767312000000,
  "appEvents": [
    {
      "id": "evt_01J…",
      "app": "vfd",
      "type": "app.crashed",
      "at": 1767312000000,
      "actor": "supervisor",
      "exit": { "kind": "signaled", "code": 9 },
      "detail": "exited after 3s; restart in 1s"
    }
  ],
  "appEventsCursor": "evt_01J…",
  "appEventsDropped": 0
}
```

Rules:

- `apps` and `appEvents` are optional. An older device omits them, and the server
  records `unknown`.
- `appsObservedAt` and `appEventsCursor` are required when their arrays are
  present.
- `appEvents` carries at most 50 new events per heartbeat. If more were produced,
  the device sends the newest 50 and sets `appEventsDropped` to the count it did
  not send. The server can backfill with `APP_EVENTS`.
- The frame remains device-signed like every other telemetry frame.
- Both payloads are snapshots, not deltas. A full snapshot is small and avoids a
  lost-delta bug. The server deduplicates events by `(device_id, event_id)`.

---

## 7. Server REST contract

Base: `/v1`. All routes require a cookie session or an API key, and an
organization context. Device access is checked against the caller's organization
before any app is read.

### 7.1 `GET /v1/devices/:imei/apps`

Query: `refresh=true` (optional) dispatches `APP_LIST` first.

Response `200`:

```json
{
  "deviceId": "…",
  "configVersion": 7,
  "observedAt": 1767312000000,
  "stale": false,
  "supervisor": { "reachable": true, "version": "1", "redactionSpecVersion": 1 },
  "apps": [
    {
      "name": "vfd",
      "desired": {
        "cmd": "/home/apps/vfd/run.sh",
        "dir": "/home/apps/vfd",
        "port": 3000,
        "expose": "loopback",
        "autostart": true,
        "envKeys": ["TZ"],
        "secrets": ["API_KEY"],
        "artifacts": [
          { "name": "vfd", "sha256": "…", "kind": "dir", "arch": "arm64" }
        ]
      },
      "observed": {
        "state": "running",
        "startedAt": 1767311000000,
        "restarts": 0,
        "lastExit": null,
        "nextStartAt": null
      },
      "exposure": {
        "mode": "loopback",
        "bind": "127.0.0.1",
        "address": "",
        "tokenRequired": false
      },
      "drift": { "state": "in_sync", "detail": "version 7 is running" },
      "lastEvent": { "type": "app.started", "at": 1767311000000 },
      "actions": ["stop", "restart", "expose", "logs", "events"]
    }
  ]
}
```

Rules:

- `desired` comes from the stored signed config. It is present even when the device
  is offline.
- `observed` is the last snapshot. When there is none, `state` is `unknown` and
  `stale` is true.
- `exposure` is the last known exposure. `address` is empty when not exposed.
- `drift` uses the existing `deploystate.Compare` result. `unknown` is never
  rendered as healthy.
- `actions` is the subset the caller may perform. The server computes it from
  state, exposure and permission; the console does not guess. Examples:
  `start` when not running, `stop` when running or backing off, `restart` when
  running, `expose` when not exposed, `unexpose` when exposed, `logs` and
  `events` always.
- `envKeys` are names only. `secrets` are names only. Values never leave the
  device or the secret store.
- An app present in the config but absent from the observation is `state:
  "unknown"` with `drift: "app_changed"` or `"unknown"` as appropriate, not
  omitted.

### 7.2 `GET /v1/devices/:imei/apps/:name`

Same shape as one element of `apps`, plus `configVersion` and `observedAt` at the
top level. `404 RESOURCE_NOT_FOUND` with `details.reason = "app_not_found"` when
the name is in neither the desired nor the observed set.

### 7.3 `GET /v1/devices/:imei/apps/:name/logs?lines=200`

Dispatches `APP_LOGS` and waits up to 15 seconds, mirroring `LOGS_FETCH`.

- `200`:

```json
{
  "app": "vfd",
  "lines": 200,
  "truncated": false,
  "redacted": true,
  "redactions": 2,
  "output": "…",
  "observedAt": 1767312000000,
  "dispatchId": "…"
}
```

- `202` when the device has not answered:

```json
{
  "app": "vfd",
  "status": "pending",
  "dispatchId": "…",
  "message": "the device has not answered yet; poll the dispatch id"
}
```

- `lines` is clamped to `1..1000`, default `200`.
- `404` when the app is not in the desired set.
- `502`/`200` with a failed command result when the device reports
  `redaction_failed` or `app_logs_unavailable`; the body carries
  `details.reason`. Raw output is never returned.
- An offline device does not produce an error: the existing command plane queues
  the command, so the answer is `202` with the dispatch id.

### 7.4 `POST /v1/devices/:imei/apps/:name/start`

`POST …/stop`, `POST …/restart` are identical in shape.

Response `202`:

```json
{
  "dispatchId": "…",
  "command": "APP_START",
  "app": "vfd",
  "status": "pending",
  "delivery": "websocket|fcm|queued"
}
```

Rules:

- The command goes through the existing risk gate. A command that needs
  confirmation returns `428 STEP_UP_REQUIRED` with the challenge, exactly like any
  other risky command. The console retries with the token.
- The handler does not wait for the app to reach `running`. It returns the dispatch
  id; the console watches the command result and the next app snapshot.
- `404` for an app not in the desired set. `409` is not used for "already running";
  the supervisor makes start idempotent.

### 7.5 `POST /v1/devices/:imei/apps/:name/expose`

Request:

```json
{ "bind": "loopback" }
```

or

```json
{ "bind": "lan" }
```

`bind` defaults to `loopback`. The device mints the token; the client never sends
one.

Response `200` (device answered within 15 seconds):

```json
{
  "dispatchId": "…",
  "app": "vfd",
  "bind": "lan",
  "address": "http://192.168.1.20:3000",
  "tokenRequired": true,
  "token": "…"
}
```

Response `202` (device did not answer):

```json
{
  "dispatchId": "…",
  "app": "vfd",
  "status": "pending",
  "message": "the device has not answered yet; poll the dispatch id for the token"
}
```

Token handling — mandatory:

- The token is **sensitive one-time data**. The server returns it to the caller in
  the expose response or, for a `202`, in the first read of
  `GET /v1/command/:dispatchId/status` that sees it.
- The first read that returns the token marks the command's
  `sensitive_result_consumed_at`. Every later read returns the redacted result
  (`{app, bind, address, tokenRequired}`) with no token.
- The token is never stored in the command history, the app event timeline, the
  audit log, telemetry or the console's persisted state.
- If the caller loses the token, they call Unexpose and Expose again. A new token
  is minted.
- `bind=lan` is high risk and **always requires step-up**. `bind=loopback` is
  local-only and is still high risk because it starts a proxy; it also requires
  step-up.

`POST /v1/devices/:imei/apps/:name/unexpose` takes no body and returns `202` with
the dispatch id. It is medium risk.

### 7.6 `GET /v1/devices/:imei/apps/:name/events?limit=50&before=<eventId>`

Response `200`:

```json
{
  "app": "vfd",
  "events": [
    {
      "id": "evt_01J…",
      "app": "vfd",
      "type": "app.crashed",
      "at": 1767312000000,
      "actor": "supervisor",
      "actorId": "",
      "dispatchId": "",
      "exit": { "kind": "signaled", "code": 9 },
      "nextStartAt": 1767312010000,
      "detail": "exited after 3s; restart in 1s"
    }
  ],
  "nextBefore": "evt_01J…",
  "observedAt": 1767312000000,
  "truncated": false
}
```

Rules:

- Newest first. `limit` is clamped to `1..200`, default `50`.
- `before` is an event id cursor.
- `404` when the app is not in the desired or observed set.
- Events are stored from telemetry and from on-demand `APP_EVENTS` reads.
  Duplicate `(device_id, event_id)` rows are ignored.
- The server redacts nothing further: the device already redacted the event
  `detail`. The server does not add a second redaction pass, because it does not
  know the app's secret values.

### 7.7 `POST /v1/devices/:imei/apps/refresh`

Dispatches `APP_LIST` and waits up to 10 seconds.

- `200` with the same body as §7.1 when the device answers.
- `202` with `{ "status": "pending", "dispatchId": "…" }` otherwise.
- Rate limit: one refresh per device per 5 seconds per caller. A console that
  refreshes in a loop must not become a command amplifier.

### 7.8 App environment settings

Environment values are part of what runs, so they are **config changes**, not
runtime pokes. The console edits them; the server merges them into the signed
config and the device applies them. A secret value never enters the config
document.

#### `GET /v1/devices/:imei/apps/:name/env`

Response `200`:

```json
{
  "app": "vfd",
  "configVersion": 7,
  "canEdit": true,
  "vars": [
    { "key": "TZ", "value": "Europe/London", "secret": false, "source": "manifest" },
    { "key": "FEATURE_FLAG", "value": "on", "secret": false, "source": "override" },
    { "key": "API_KEY", "secret": true, "source": "secret" }
  ]
}
```

Rules:

- `source` is `manifest`, `override` or `secret`.
- A secret var has no `value`. It is never returned, even to a caller who may edit
  it.
- `canEdit` is true only when the caller holds `device.deploy`.
- `404` when the app is not in the desired set.
- Permission: `hosted_apps.read`.

#### `PUT /v1/devices/:imei/apps/:name/env`

Request:

```json
{
  "vars": [
    { "key": "FEATURE_FLAG", "value": "on" },
    { "key": "API_KEY", "value": "sk-…", "secret": true }
  ],
  "restart": true
}
```

Behaviour:

- **Upsert, not replace.** Omitted keys are left alone. Use `DELETE` to remove a
  key.
- A plain value is stored as an **override** and merged into the app's env in the
  compiled config. It wins over the manifest's `[app.env]`.
- A `secret: true` value is wrapped to the device's secret key and stored in the
  existing encrypted secret store. It is written to the app's `.env` at apply
  time and never enters the config document.
- A `secret: true` entry with no value is a validation error. To keep a stored
  secret, omit the key.
- `restart` is optional. When omitted it comes from the app's `envApplyMode`:
  `restart` → true, `save_only` → false. An explicit `restart` overrides the
  setting for that save. When true, the device restarts the app whose env changed
  after applying (A16). When false, the config is applied and the app keeps
  running until the user restarts it.
- The server creates a new config version from the stored document, replaces the
  app's env nodes with **manifest env + overrides**, re-signs, stores and delivers
  it. The manifest remains the base; the override wins.
- Response `202`:

```json
{
  "app": "vfd",
  "configVersion": 8,
  "dispatchId": "…",
  "delivery": "websocket|fcm|queued",
  "restart": true,
  "vars": [
    { "key": "FEATURE_FLAG", "value": "on", "secret": false, "source": "override" },
    { "key": "API_KEY", "secret": true, "source": "secret" }
  ]
}
```

- Permission: `device.deploy`. Env changes are config changes; `hosted_apps.write`
  alone cannot change them.
- Risk: governed by the app's `envStepUpMode`. `always` requires step-up for every
  env write; `deploy_policy` follows the deployment's deploy risk policy.
- Validation: key `^[A-Z_][A-Z0-9_]*$` and ≤ 64 characters; value ≤ 8 KiB; at most
  64 vars per app. A plain value that is secret-shaped is refused with
  `config_carries_secret` and a hint to mark it secret.

#### `DELETE /v1/devices/:imei/apps/:name/env/:key`

- Removes an override or secret for the key. The manifest value, if any, is used
  again.
- Creates a new config version and applies it; the app restarts if its env
  changed.
- `204` when there was nothing to remove; `202` with a dispatch id otherwise.
- Permission: `device.deploy`.

Env precedence:

```
manifest [app.env]  <  console override
secret env          separate, and wins for its key
```

A key cannot be both plain and secret. Setting it as secret removes the plain
override for that key.

The server retains the **base compiled config** (the manifest-only document)
alongside the effective signed document. An override is applied on top of the
base, so deleting it restores the manifest value rather than leaving the old
override in place. The effective document is what is signed, stored and delivered.

Env changes and drift: the config version changes, so drift reflects them. The
console shows the new version and waits for `device_ready` and the app's
`app.started`/`app.restarted` event.

Secret key requirement: if the device has no secret public key, setting a secret
env fails with `env_secret_write_failed`; plain env still works.

#### `GET /v1/devices/:imei/apps/:name/settings`

Response `200`:

```json
{
  "app": "vfd",
  "envApplyMode": "restart",
  "envStepUpMode": "deploy_policy",
  "defaults": {
    "envApplyMode": "restart",
    "envStepUpMode": "deploy_policy"
  },
  "canEdit": true
}
```

Rules:

- `envApplyMode` is `restart` or `save_only`.
- `envStepUpMode` is `always` or `deploy_policy`.
- `defaults` carries the server defaults so the console can show what "reset"
  means.
- `canEdit` is true only with `device.deploy`.
- Permission: `hosted_apps.read`.

#### `PATCH /v1/devices/:imei/apps/:name/settings`

Request (partial):

```json
{ "envApplyMode": "save_only", "envStepUpMode": "always" }
```

Rules:

- Only the supplied fields change.
- `device.deploy` required.
- The settings apply to subsequent env saves; they do not retroactively change a
  config already stored.
- Audited with the old and new values.

### 7.10 Estate-wide list — deferred

`GET /v1/apps` is **not part of v1**. The v1 surface is per device. A cross-device
view needs its own pagination, permission and performance design, and it must not
delay the device surface.

---

## 8. State, exposure and event model

### 8.1 App state

The supervisor's state machine is unchanged:

```
(absent) → STOPPED → STARTING → RUNNING
                ↑         │ crash
                │         ▼
             BACKOFF ←────┘
                │ failures > N
                ▼
             FAILED
```

`failed` does not auto-heal. An explicit Start is the only way out.

### 8.2 Exposure state

Exposure is a separate axis from app state:

| Exposure | Meaning |
|:--|:--|
| `not_exposed` | No proxy is listening. |
| `loopback` | Reachable from the device itself. |
| `lan` | Reachable on the local network with a token. |
| `expose_failed` | The last expose attempt failed; the app keeps running. |

An app can be `running` and `not_exposed`, or `stopped` and still `lan`-exposed
(the proxy will fail to reach a dead app; the console shows both facts rather than
hiding one).

### 8.3 App events

Event types:

| Type | Actor | When |
|:--|:--|:--|
| `app.started` | user or supervisor | The process started. |
| `app.stopped` | user | An explicit stop completed. |
| `app.restarted` | user | A restart completed. |
| `app.exited` | supervisor | The process exited on its own with code 0. |
| `app.crashed` | supervisor | The process exited non-zero or by signal. |
| `app.backoff` | supervisor | A restart was scheduled; carries `nextStartAt`. |
| `app.failed` | supervisor | The failure cap was reached; no more restarts. |
| `app.recovered` | supervisor | A previously backing-off app is running again. |
| `app.exposed` | user | A proxy started; carries bind, address and tokenRequired. |
| `app.unexposed` | user | A proxy stopped. |

Event fields:

- `id`: stable, unique per device. A ULID or a monotonic sequence is acceptable.
- `app`, `type`, `at` (wall-clock ms), `actor` (`user|supervisor|system`).
- `actorId` and `dispatchId` when the event came from a command.
- `pid` and `exit` when the supervisor observed a process exit.
- `nextStartAt` for backoff.
- `detail`: a short, redacted sentence.

Retention:

- Supervisor: last 200 events per app in memory, and a JSONL file under
  `meta/events/<app>.jsonl` bounded to 500 events or 30 days, whichever first.
- Server: `app_events` table, bounded to 1000 events per app or 30 days,
  whichever first. A background prune enforces it.
- API: `limit` 1..200, default 50.

The timeline is the app's own history. The platform audit is separate: a control
action appears in both, because one answers "what happened to this app" and the
other answers "who did what on this server".

### 8.4 Precedence

The console shows one state per app, and it must be unambiguous:

| Situation | State shown | Badge |
|:--|:--|:--|
| No config for the device | `unknown` | "No config" |
| Device never reported apps | `unknown` | "Not reported" |
| Snapshot older than 3 heartbeats, or device offline | last known state, `stale: true` | "Stale" |
| App in config, not in snapshot | `unknown` | "Not installed" |
| App running | `running` | "Running" |
| App stopped | `stopped` | "Stopped" |
| App waiting out backoff | `backoff` | "Restarting" |
| App exceeded the failure cap | `failed` | "Failed" |
| Version/digest mismatch | observed state + drift | "Drifted" |
| Exposure active | app state + exposure | "Exposed" / "LAN" |

### 8.5 Environment model

- The manifest's `[app.env]` is the base.
- A console **plain override** wins over the manifest for its key.
- A **secret env** value is separate: it is written to the app's `.env` and never
  enters the config document. A key cannot be both plain and secret; the secret
  form wins and the plain override is removed.
- Deleting an override or secret falls back to the manifest value, if any.
- Env changes create a new config version. The app's `envApplyMode` decides what
  happens next: `restart` restarts the app whose env changed; `save_only` applies
  the config and leaves the app running until the user restarts it.
- Env writes are governed by `envStepUpMode`: `always` requires step-up for every
  env write; `deploy_policy` follows the deployment's deploy risk policy.
- The device applies plain env from the config and secret env from the `.env`
  before spawn.
- The console never shows secret values; it shows the key and `secret: true`.

---

## 9. Authorization

| Operation | Permission | Scope |
|:--|:--|:--|
| List apps, read one app, read logs, read events | `hosted_apps.read` | `devices:*` |
| Start, stop, restart | `hosted_apps.write` (new) | `devices:*` |
| Expose, unexpose | `hosted_apps.write` (new) | `devices:*` |
| Read app env (keys, plain values, secret names) | `hosted_apps.read` | `devices:*` |
| Write app env (plain override or secret value) | `device.deploy` (unchanged) | device |
| Read app settings (env apply mode, env step-up mode) | `hosted_apps.read` | `devices:*` |
| Write app settings | `device.deploy` (unchanged) | device |
| Deploy / change the app set | `device.deploy` (unchanged) | device |
| Terminal / shell | `devices.shell.*` (unchanged) | device |

The `apps` device surface currently maps read-only to `hosted_apps.read`. It gains
`Write: ActionHostedAppsWrite`. The fixed roles get `hosted_apps.write` for
`admin` and above; `operator` and `viewer` keep read.

A caller who may read the config for deploy does not automatically get
`hosted_apps.read`, and the reverse holds. The two permissions answer different
questions: "what should run" versus "what is running".

Env writes and env settings are deliberately `device.deploy`, not
`hosted_apps.write`: changing an env value changes what the app runs with, so it
belongs with the authority that changes what runs. The console hides the env
editor and the env settings without `device.deploy`.

The expose token is returned only to a caller who holds `hosted_apps.write` on the
device, and only once. Expose always requires step-up, whatever the role holds.

---

## 10. Risk, confirmation and audit

- `APP_LIST`, `APP_LOGS`, `APP_EVENTS` and `APP_ENV` are low risk and read-only.
- `APP_START`, `APP_STOP` and `APP_RESTART` are medium risk, matching the existing
  app commands.
- `APP_EXPOSE` is **high risk**: it starts a network-facing proxy. **It always
  requires step-up**, regardless of the deployment's general risk policy.
- `APP_UNEXPOSE` is medium risk.
- Env writes are config changes. Their step-up behaviour is the app's
  `envStepUpMode`: `always` requires step-up, `deploy_policy` follows the
  deployment's deploy risk policy. They are audited as config changes.
- Changes to the app's env settings (`envApplyMode`, `envStepUpMode`) are audited
  with the old and new values.
- Every control command is audited with: actor, organization, device, app, action,
  dispatch id, risk tier and result.
- The expose token is never audited. The audit records `tokenRequired` and the
  bind, not the token.
- Env audit entries record keys and secret flags, never values. A secret value is
  never written to the audit entry.
- Every explicit refresh (`POST …/apps/refresh`) is audited.
- Passive telemetry is not audited per heartbeat; it updates the snapshot, stores
  new events and broadcasts them.
- Log reads are audited at `hosted_apps.read` with the app name, line count and
  `redactions` count. The log body and the redacted values are not copied into the
  audit entry.

---

## 11. Errors and limits

| Condition | API result |
|:--|:--|
| Device not in caller's org | `404 RESOURCE_NOT_FOUND` (existence is not leaked) |
| App not in desired or observed set | `404 RESOURCE_NOT_FOUND`, `details.reason = "app_not_found"` |
| Device offline | Command is queued; `202` with dispatch id |
| Supervisor unreachable | Command result `failed`; `200` with the command status and `details.reason = "app_runtime_unreachable"` on the status read |
| Redaction failed | Read fails; `details.reason = "redaction_failed"`; no raw output |
| Device did not answer in the wait window | `202` with dispatch id |
| Command timed out | `504 DEVICE_COMMAND_TIMEOUT` on the command status |
| Confirmation required | `428 STEP_UP_REQUIRED` |
| Expose without step-up | Always `428 STEP_UP_REQUIRED`; the proxy is not started until the challenge is answered |
| Expose without a usable token path | `422`/`400` with `details.reason = "expose_token_required"`; no proxy is started |
| Env write without `device.deploy` | `403 AUTHZ_INSUFFICIENT_PERMISSIONS` |
| Plain env value that is secret-shaped | `400 VALIDATION_FAILED`, `details.reason = "config_carries_secret"` |
| Secret env on a device with no secret key | `400 VALIDATION_FAILED`, `details.reason = "env_secret_write_failed"` |
| Invalid env key or oversized value | `400 VALIDATION_FAILED`, `details.reason = "env_key_invalid"` / `"env_value_too_large"` |
| Invalid env setting value | `400 VALIDATION_FAILED`, `details.reason = "env_setting_invalid"` |
| No config | `200` with `apps: []`, `configVersion: 0`, `state: "unknown"`; not a 404 |

Limits:

- App log lines: `1..1000`, default `200`.
- App log bytes: the supervisor's 64 KiB tail cap, and at most 64 KiB in one
  command result.
- App events per request: `1..200`, default `50`.
- App events retention: 500 per app on the device, 1000 per app on the server, 30
  days on both.
- App name: the manifest rule `^[a-z0-9][a-z0-9-]*$`, at most 32 characters.
- Env key: `^[A-Z_][A-Z0-9_]*$`, at most 64 characters.
- Env value: at most 8 KiB.
- Env vars per app: at most 64.
- Env secret values: write-only, never returned, never in the config document.
- Env apply mode: `restart` (default) or `save_only`.
- Env step-up mode: `always` or `deploy_policy` (default).
- Apps per device: the manifest's existing cap.
- Refresh rate: one per device per 5 seconds per caller.
- Expose token: one-time display, never stored.
- Expose step-up: always required, no policy bypass.

---

## 12. Compatibility and rollout

The contract is additive:

- An older device does not implement `APP_LIST`, `APP_LOGS`, `APP_EVENTS`,
  `APP_ENV`, `APP_EXPOSE` or `APP_UNEXPOSE`; the dispatcher reports
  `unsupported command type`, which the server surfaces as
  `app_state_unavailable` / `app_logs_unavailable` / `app_events_unavailable` /
  `app_env_unavailable` / `app_expose_failed`. The console says "this device build
  does not support it" rather than showing a blank surface.
- An older device omits the telemetry `apps` and `appEvents` fields. The server
  records `unknown` and still lists the desired apps from the config.
- An older device without the high-entropy redactor reports no
  `redactionSpecVersion`. The server records the absence and the console shows a
  "this build predates the shared redaction spec" warning on logs and event
  detail. The server cannot redact on the device's behalf, so the warning is the
  honest answer.
- An older device applies a new config but may not auto-restart a changed app.
  The console offers Restart as the fallback; the config and the `.env` are still
  applied.
- An older server ignores the telemetry fields. Nothing breaks; the console simply
  has no state or timeline until the server is upgraded.
- The old text command results are accepted and normalised during the transition.

Rollout order:

1. Shared redaction spec and golden corpus; server redactor high-entropy pass.
2. Supervisor `status`, capped/redacted `logs`, `events`, `env`, `expose`/
   `unexpose`.
3. Device `APP_LIST`, `APP_LOGS`, `APP_EVENTS`, `APP_ENV`, `APP_START`,
   `APP_STOP`, `APP_RESTART`, `APP_EXPOSE`, `APP_UNEXPOSE`; telemetry `apps` +
   `appEvents`.
4. Server read model, event store, env override store and config merge, per-app
   env settings, endpoints, token handling, permission and audit.
5. Console device Apps tab with timeline, logs, env editor, env settings and full
   control.
6. Console `/app/apps` device-scoped view.

---

## 13. Acceptance criteria

### Android

- `APP_LIST` returns every registry app with a valid state, and `unknown` is never
  invented for an app the supervisor can see.
- `APP_LOGS` returns the tail, sets `truncated` when either cap applies, and
  redacts exact `.env` secrets, the server redactor's pattern families and
  high-entropy tokens. A redaction failure returns `redaction_failed` and no
  output.
- `APP_EVENTS` returns the timeline newest first and honours the `before` cursor.
- `APP_ENV` returns plain keys and values and secret **names** only; no secret
  value is ever in the result.
- A new config that changes an app's env or secrets restarts that app after
  applying.
- `APP_EXPOSE` starts a proxy, mints a token for `lan`, and returns it once.
  `APP_UNEXPOSE` stops it. A non-loopback bind without a token is refused.
- `APP_RESTART` is registered, signed, and reports the final state.
- An unreachable supervisor, an unknown app and a refused start all return
  `success: false` with the documented reason.
- Telemetry carries `apps`, `appsObservedAt`, `appEvents`, `appEventsCursor` and
  the redaction spec version when the supervisor is reachable.
- Tests cover: running/stopped/backoff/failed, truncated logs, redaction (exact
  secret, pattern, high entropy, failure, shared corpus), events and cursor,
  env read and apply/restart, expose/unexpose, unknown app, unreachable
  supervisor, and a name that fails validation.

### Server

- `GET /v1/devices/:imei/apps` returns desired apps with no device online, and
  observed state, exposure and last event when a snapshot exists.
- `stale` is true when the snapshot is old or the device is offline; `unknown` is
  never rendered as healthy.
- Start/stop/restart/expose/unexpose dispatch the correct signed command and return
  a dispatch id.
- Expose always returns `428 STEP_UP_REQUIRED` until the challenge is answered;
  there is no policy bypass.
- The expose token is returned once and is absent from command history, audit,
  telemetry and later status reads.
- Env read returns plain values and secret names; env write stores plain overrides
  and encrypted secrets, creates a new config version, and merges overrides into
  every deploy.
- The per-app env settings expose `envApplyMode` (`restart`/`save_only`) and
  `envStepUpMode` (`always`/`deploy_policy`), with server defaults.
- An env write honours `envApplyMode` and `envStepUpMode`; `save_only` leaves the
  app running, and `always` requires step-up.
- `hosted_apps.read` cannot control; `hosted_apps.write` cannot deploy; env writes
  require `device.deploy`.
- Logs clamp lines, return redacted output, and return `202` when the device does
  not answer.
- Events are stored, deduplicated and paginated by cursor.
- Audit entries exist for control, env changes and refresh, and contain no token
  or env value.
- There is no `GET /v1/apps` in v1.
- Tests cover: no config, no observation, stale observation, drift, offline device,
  supervisor failure, redaction failure, high-entropy redaction, expose token
  consumption, expose step-up, events pagination, env precedence, secret masking,
  config merge, and confirmation required.

### Console

- The device Apps tab and the device-scoped `/app/apps` view render without a
  placeholder.
- Each row shows state, exposure, drift, autostart and last start.
- Start/Stop/Restart/Expose/Unexpose are hidden or disabled without
  `hosted_apps.write`; expose always runs the step-up challenge.
- The expose token is shown once with a copy action and a warning; it is not
  persisted and cannot be fetched again.
- The env editor shows plain values and secret keys, masks secret values, refuses
  plain secret-shaped values with a hint, and shows each var's source.
- Apps settings offer both env options per app: apply mode (`restart`/`save_only`)
  and step-up mode (`always`/`deploy_policy`).
- Saving env shows the new config version and whether the device applied it; it
  restarts automatically in `restart` mode, and shows a pending restart plus a
  Restart action in `save_only` mode.
- Logs open in a panel, show truncation and redaction notices (including
  high-entropy matches), and can be copied or downloaded.
- The event timeline shows type, time, actor, outcome and detail.
- Empty states distinguish: no config, device offline, supervisor unreachable,
  not reported, app not found, redaction failure, missing redaction spec.
- The per-page preference is honoured.
- Deep links work.
- No cross-device app aggregation is present.

## 14. Decisions recorded

All previously open items are locked:

1. **High-entropy thresholds:** length ≥ 24, Shannon entropy ≥ 4.0 bits/char, two
   character classes, with UUID/digest exclusions. The values live in the shared
   redaction spec.
2. **Env apply mode:** a per-app setting with `restart` (default) and
   `save_only`.
3. **Env step-up mode:** a per-app setting with `always` and `deploy_policy`
   (default).
4. **Env ownership:** the manifest is the base, a console override wins, and
   overrides are merged into every compiled config so a later CLI deploy does not
   drop them.

Changing any of these is a contract change: update the shared redaction spec or
the app settings defaults, and bump the contract version.
