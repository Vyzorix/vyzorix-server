# Telemetry and device events

**Status:** shipped. Server: `apps/api/internal/domain/telemetry/`, the device
telemetry handler, `apps/api/internal/ws/telemetry_filter.go`, and the
device-events handlers. Device: `cloud-connector/.../telemetry/`.
**Related:** `DEVICE_ONBOARDING.md`, `ALERTING.md` (rules that read telemetry),
`WEBSOCKET_SYSTEM.md` (the transport).

Telemetry is the periodic "how am I" sample from a device. Events are discrete
things that happened. They have different lifetimes: telemetry is a time series
you chart, events are a ledger you search.

---

## 1. The cadence

The interval comes from the **config** (`vvv hb 60s`), not a constant, so the
server can slow reporting without shipping a new APK. A value below the device's
minimum is clamped. A frame is also sent on **every socket connect**, so a device
that has been offline reports as soon as it can reach the server.

---

## 2. The frame

`domain/telemetry/telemetry_entity.go` is the source of truth. The frame is a
large structured sample; the groups are:

| Group | Fields (examples) |
|:------|:------------------|
| Identity | `type`, `deviceId`, `timestamp`, `appVersion`, `configVersion`, `activeDevice`, `appDigests` |
| Uptime / thermal | `uptime` (seconds), `thermalTemp` (battery °C), `thermalStatus`, `thermalHeadroom`, `thermalZones[]` |
| CPU | `cpuPercent`, `cpuCores`, `cpuCorePercent[]`, `cpuFreqKHz[]`, `load1/5/15`, `procRunning`, `procTotal` |
| Memory | `memoryUsedBytes`, `memoryTotalBytes`, `memoryAvailableBytes`, `memoryPercent`, `swapUsed/Total`, `memoryCached/Buffers/Slab/Dirty/Writeback` |
| App/native heap | `appHeapUsedBytes`, `appHeapMaxBytes`, `appHeapPercent`, `nativeHeapUsed/Total` |
| GC / process | `gcCount`, `gcTimeMs`, `pssBytes`, `rssBytes`, `threadCount`, `processRead/WriteBytes` |
| GPU | `gpuPercent`, `gpuAvailable` |
| Battery | `batteryLevel`, `batteryCharging`, `batteryTemperatureC`, `batteryVoltageMv`, `batteryHealth`, `batteryCurrentUa`, `batteryPlugged`, `batteryTechnology`, `batteryChargeCounterUah`, `batteryEnergyCounterNwh` |
| Network | `networkConnected`, `networkTransports`, `networkValidated`, `networkRx/TxBytes`, `networkRx/TxBps`, `networkLinkDown/UpKbps`, `networkUtilizationPercent`, `networkMetered`, `networkInterfaces[]` |
| Container network | `containerRx/TxBytes`, `containerRx/TxBps`, `containerRx/TxErrors`, `containerRx/TxDropped` |
| Storage | `storageDataFree/TotalBytes`, `storageEmulatedFree/TotalBytes` |
| Power / display | `powerSaveMode`, `deviceIdleMode`, `interactive`, `displayWidthPx`, `displayHeightPx`, `displayDensityDpi`, `displayRefreshRateHz`, `lowRamDevice`, `deviceLocked` |
| Security signals | `rootDetected`, `selinuxEnforcing`, `emulator`, `riskScore`, `riskTier` |
| Wi-Fi identity | `wifiRssiDbm`, `wifiFrequencyMhz`, `wifiSsid`, `wifiBssid`, `ipAddresses`, `dnsServers` |
| Location | `locationAccuracyM`, `locationProvider`, `locationAt`, `locationCountry`, `locationArea`, plus the raw coordinates |
| Capability flags | `appStorageAvailable`, `uidNetworkAvailable`, `installedAppsAvailable`, `wifiIdentityAvailable`, `locationAvailable` |

Two conventions matter:

- **`uptime` is seconds, not milliseconds.**
- **A capability flag means "this device can report that group".** When a flag
  is false the corresponding numbers are absent, not zero. That is how a
  dashboard tells "no audio/GPU/app-list API on this device" from "device not
  reporting". The legacy `audioMode`/`bufferLevel`/`speakerOn` fields are still
  sent as zeros for schema compatibility; this agent has no audio engine.

`riskScore`/`riskTier` are reported by the device and used by the
`device_risk_score` alert metric and the warn/crit thresholds in device settings;
the server does not compute them.

---

## 3. What the server does with it

- **Stores** each frame with the indexed readings (`cpu`, memory, battery,
  thermal, storage, network, GC, PSS, threads, Wi-Fi, location) so dashboard
  queries do not parse the payload.
- **Feeds alerting.** Every telemetry metric listed in [Alerting](ALERTING.md)
  is read from the latest sample per device; the estate series aggregates them.
- **Streams to the dashboard** over the live channel, filtered by
  `ws/telemetry_filter.go` so a subscriber receives only the devices it may see.
- **Exposes history and statistics** for the diagnostics and telemetry views.

Retention is per organisation (see [Background Workers](BACKGROUND_WORKERS.md));
the retention worker trims telemetry, device logs and audit logs on its schedule.

---

## 4. Device events

An event is a thing that happened: a connection, a command, a state change, an
error. Events are stored per device and queryable:

| Endpoint | Returns |
|:---------|:--------|
| `GET /v1/dashboard/device/:imei/events` | Events for one device. |
| `GET /v1/dashboard/events/recent` | The most recent events across devices. |
| `GET /v1/dashboard/events/types/:type` | Events of one type. |
| `GET /v1/dashboard/events/:id` | One event. |

All four need `devices.logs.read` at `devices:*`. Telemetry history needs
`devices.telemetry.read` at `telemetry:*`.

---

## 5. Honest limits

- **A device that is offline is invisible.** Telemetry is push-only; there is no
  server-side poll. The "no data" alert state is exactly "the device stopped
  reporting", which is why `on_no_data` exists.
- **Capability flags are the only way to tell "unsupported" from "zero".**
- **The audio fields are structurally zero.** They exist for compatibility.
