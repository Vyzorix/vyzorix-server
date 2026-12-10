# Document Index

> **Internal documentation.** This folder is the authoritative set for people working on
> the server: architecture, contracts, and operations. It is not the public
> documentation. The user-facing docs live in `Vyzorix/vyzorix` under `docs/` and are
> published at <https://vyzorix.github.io/documentation/>.

## Platform (device, container, CLI, deploy)

Start with the overview; the index groups everything by task.

- [Platform Overview](VYZORIX_PLATFORM_OVERVIEW.md) — How the whole platform fits together: the four device layers, the three workflows, the vocabulary.
- [Platform Docs Index](VYZORIX_DOCS_INDEX.md) — Every platform document, grouped by task.
- [Platform Glossary](VYZORIX_GLOSSARY.md) — The platform's vocabulary, defined (complements the server [Glossary](GLOSSARY.md) below).
- [CLI Reference](CLI_REFERENCE.md) — The `vyzorix` command: install, login, deploy, secrets, exit codes.
- [Manifest Reference](MANIFEST_REFERENCE.md) — `vyzorix.toml`, field by field.
- [Deploy Pipeline](DEPLOY_PIPELINE.md) — The deploy path, stage by stage, and the failure model.
- [Deploy Server API](DEPLOY_SERVER_API.md) — The deploy endpoints and their auth groups.
- [Deploy Credentials](DEPLOY_CREDENTIALS.md) — Device-scoped CI tokens.
- [Deploy Secrets](DEPLOY_SECRETS.md) — The encrypted secret channel.
- [Device Onboarding](DEVICE_ONBOARDING.md) — From a fresh APK to a registered device.
- [APK Distribution](APK_DISTRIBUTION.md) — First install, OTA, and the private-repo trap.
- [Device Commands & Signing](DEVICE_COMMANDS_AND_SIGNING.md) — Commands and the three signing domains.
- [Container Filesystem](CONTAINER_FILESYSTEM.md) — Every folder and its purpose.
- [Container Android APIs](CONTAINER_ANDROID_APIS.md) — The bridge: Android APIs from inside the container.
- [Container Terminal](CONTAINER_TERMINAL.md) — The interactive shell, PTY and reattach.
- [App Runtime](APP_RUNTIME.md) — The supervisor and the `app-*` CLI.
- [App Exposure](APP_EXPOSURE.md) — Reaching an app over the network.
- [Hosted Apps Contract](HOSTED_APPS_CONTRACT.md) — The app surface: state, redacted logs, event timeline, full control, and the Android/server/console contract.
- [Telemetry & Events](TELEMETRY_AND_EVENTS.md) — The telemetry frame, capability flags, storage and alerting, and the device event ledger.

## Hardening & Security

- [Error System](ERROR_SYSTEM.md) — The structured error response shape, error codes, the three ways handlers return errors, and what was removed.
- [Error Codes](ERROR_CODES.md) — Every error code explained: what it means, when it fires, HTTP status, retryability.
- [Tracing](TRACING.md) — How the X-Trace-ID correlation ID flows through response headers, logs, and audit entries.
- [Log Redaction](LOG_REDACTION.md) — How passwords, API keys, JWTs, and emails get masked in log output.

## Risk & Audit

- [Risk & Confirmation](RISK_AND_CONFIRMATION.md) — Risk tiers, the evaluator, confirmation token flow, MFA requirements.
- [Audit System](AUDIT_SYSTEM.md) — Audit entry fields, what gets audited, the buffered channel writer, command execution audit trail.

## Database

- [Database Migrations](DATABASE_MIGRATIONS.md) — Domain-grouped steps, the name-keyed ledger, transactional DDL, the table-rebuild pattern.

## Core Features

- [Authentication](AUTHENTICATION.md) — Login, sessions, passwords, MFA (TOTP, backup codes, passkeys), step-up, OAuth, CSRF, API keys, known browsers, account lockout.
- [Organizations](ORGANIZATIONS.md) — Multi-tenancy model, roles, membership, invitations.
- [Devices](DEVICES.md) — Inbox enrolment, status, settings, thresholds, tags, commands, deregistration/restore, transfer, events.
- [Command Execution](COMMAND_EXECUTION.md) — Command lifecycle, signing, delivery (WebSocket/FCM), outbox, retries.
- [Realtime Communication](REALTIME_COMMUNICATION.md) — WebSocket hub, message routing, dashboard broadcasting, telemetry.
- [WebSocket System](WEBSOCKET_SYSTEM.md) — Deep dive: Hub internals, clients, message queue, rate limiting, compression, latency tracking.
- [Update System](UPDATE_SYSTEM.md) — APK versions, GitHub webhook sync, push delivery, status tracking.
- [Assets and Installs](ASSETS_AND_INSTALLS.md) — the release console: live reads, per-device installed state, estate adoption, and console-pushed installs.
- [API Keys](API_KEYS.md) — Key structure, `action:scope` permissions, monthly quota, step-up exemption, rotation, super-admin management.
- [Background Workers](BACKGROUND_WORKERS.md) — The lifecycle registry: device deletion, invite cleanup, retention, usage stats, service-account expiry/leak scan, PTY expiry, alert evaluation, FCM retry.

## Observability & Operations

- [Alerting](ALERTING.md) — Threshold and SLO rules, the evaluation loop, instances and the state machine, silences, acknowledgement, assignment, notification policies, escalation policies, on-call schedules, and delivery.
- [Contact Points](CONTACT_POINTS.md) — Email, webhook, Slack, PagerDuty (OAuth) and Opsgenie destinations; routing; the dispatcher; delivery history.
- [Annotations](ANNOTATIONS.md) — Time-range markers on the estate timeline for correlating changes with events.
- [Metrics](METRICS.md) — Prometheus endpoint, every metric and label, scraping.
- [Caching](CACHING.md) — In-memory TTL cache, sections, invalidation, hit/miss metrics.
- [Service Lifecycle](SERVICE_LIFECYCLE.md) — Named background services, dependency-ordered start/stop, per-service health.
- [Usage Stats](USAGE_STATS.md) — Periodic self-telemetry: entity counts and feature-toggle state.

## Access & Configuration

- [Service Accounts](SERVICE_ACCOUNTS.md) — Non-human identities with scoped, rotatable tokens for automation.
- [Config Versioning](CONFIG_VERSIONING.md) — Versioned snapshots of org settings and thresholds, with restore.
- [Live Channels](LIVE_CHANNELS.md) — Org-scoped event streams (`stream/<org>/<scope>`), permission-gated subscriptions.
- [Provisioning](PROVISIONING.md) — The boot seed: users, orgs, groups, keys, grants, alert rules, contact points, service accounts, annotations and catalog apps, applied idempotently at boot.
- [GitOps provisioning](GITOPS_PROVISIONING.md) — Installing and updating applications inside device containers from a GitHub, GitLab or generic git repository.

## Architecture Decisions

- [ADR-001: Structured Errors via Middleware, not Handler-level JSON](ADR_001_STRUCTURED_ERRORS.md) — Why we moved error rendering out of handlers and into a central middleware.
- [ADR-002: Transactional DDL Migrations in SQLite](ADR_002_TRANSACTIONAL_MIGRATIONS.md) — Why we wrap migrations in transactions and why it prevents the bricking bug.
- [ADR-003: A separate C++17 build tool](ADR_003_BUILD_TOOL.md) — Why deploy artifacts are produced by `vyzorix-builder` and published to an OCI registry.

## Operations

- [Deployment](DEPLOYMENT.md) — Render, Docker Compose + Nginx, bare metal. Env vars reference.
- [Architecture](ARCHITECTURE.md) — Stack, directory layout, request lifecycle, error flow, audit flow, DI.

## Reference

- [Glossary](GLOSSARY.md) — Every term used in the codebase and docs, organized by domain.
