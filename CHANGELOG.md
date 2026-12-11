# Changelog

All notable changes to the Vyzorix server are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-11

The first server release with sharded telemetry and the 500k-connection capacity target.

### Added

- Sharded telemetry across a control shard (DB0) and N telemetry shards, routed by a
  stable organisation hash, with `org_shard_map` pins and hot-org device splitting.
- Per-shard circuit breaker with half-open probes and health checks. Reads degrade to an
  empty result; writes buffer and drop by policy instead of failing the whole estate.
- Compact telemetry rows: rollup inputs and other hot scalars in columns, the full frame
  in a compact JSON payload. Older rows still read from `frame_data`.
- `json_each` batch inserts for libSQL/Turso, with a prepared-transaction fallback for
  local SQLite or a build without JSON1.
- Per-tier rollups (1m, 15m, 1h, 1d) and per-tier retention sweeps.
- `GET /v1/instance/metrics`: a JSON runtime snapshot for instance admins covering
  WebSocket, goroutine, telemetry, rollup, retention, per-shard and limit metrics.
- Runtime metrics panel on the instance-admin System page, translated into Arabic,
  Spanish, French, Portuguese, Russian and Swahili.
- VM-derived capacity: `WS_MAX_CONNECTIONS=0` sizes from `RLIMIT_NOFILE` and supports up
  to 500,000 WebSockets. Auth hashing, PTY sessions and subscription fan-out size from
  CPU and memory.
- `cmd/shardbackfill` for seeding `org_shard_map` and `cmd/loadgen` for fleet load tests.
- `tooling/prometheus/vyzorix-alerts.yml` alert rules.

### Changed

- Telemetry ingest is asynchronous: one bounded queue and writer per shard, one commit
  per batch, capped retry with jitter and a configurable drop policy.
- Audit writes are batched (500 entries per transaction) with a 200k buffer, so a
  connection storm does not fall back to synchronous writes.
- Rate limits are keyed by authenticated user (IP only for unauthenticated requests) and
  use production defaults.
- Per-connection hub logs are debug-level. Unconfigured email, FCM, webhook and
  notification channels are silent no-ops instead of per-event error logs.
- The server refuses to start without an explicit `SHARD_COUNT`; container smoke tests
  set `SHARD_COUNT=1`.

### Fixed

- Telemetry no longer drops during a 100k-connection ramp. Verified on a 16 GB / 4 vCPU
  VM: 99,982 concurrent WebSockets, 200,080 goroutines, 100,000 frames persisted, 0
  drops, 5.7 GB RSS and about 50% CPU.
- The kernel listen backlog is reported at startup when `net.core.somaxconn` is below
  4096; the server cannot raise it without root.
- Security scans run with Go 1.27.5 and `golang.org/x/net` v0.64.0 (GO-2026-7051).

### Security

- All Vyzorix code is public.
- Service credentials remain fail-closed; an unconfigured optional provider is skipped
  rather than logged for every event.

[Unreleased]: https://github.com/Vyzorix/vyzorix-server/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/Vyzorix/vyzorix-server/releases/tag/v0.1.0
