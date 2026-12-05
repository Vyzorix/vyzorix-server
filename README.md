<div align="center">

# Vyzorix

**Turn an Android phone you already own into a personal Linux server you can reach from anywhere.**

A small estate of one to five phones, a terminal into each one, live telemetry,
signed commands, and a deploy pipeline that ships your own apps to them.

Go · Gin · SQLite · GraphQL · WebSocket · React

</div>

---

## What this is for

Most people have an old Android phone in a drawer. Vyzorix turns it into something
useful: a real Debian userspace, running on the phone, reachable from any browser,
with a shell, your own services, and an app runtime.

Vyzorix is built for **one to five devices** — a retired handset, a spare phone, a
couple of test units — not for large estates. You run the server yourself,
enrol the phones you own, and use them as a personal lab or home server.

Two things it deliberately is not:

- **Not an IT management tool.** It does not manage company phones, enforce policy,
  or lock anyone's handset down. It gives you a Linux box on hardware you already have.
- **Not production infrastructure.** The container is a `proot` userspace inside an
  app, so it does not have the isolation a real server or VM has. Treat it as a lab,
  a hobby server, or a place to run side projects — not as a hardened host for
  production workloads.

## Sharing a device with someone else

You do not have to be the only user. Invite someone to your organization, give them
only the access they need, and change or revoke it at any time:

- **Invite** by email from the console; membership is invitation-only.
- **Scope** their access per device and per action — read telemetry, open a shell,
  deploy, or manage other members.
- **Audit** every privileged action, with a full access history per organization.

A phone you share is still your phone: the owner keeps the final say on what a
member can reach.

## What the server does

This repository is the server half of Vyzorix. It handles device registration,
signed command dispatch, telemetry, OTA updates, alerting, and the multi-tenant
organization model. It exposes a REST API, a GraphQL API, and a WebSocket stream.

The other half is the device agent, [`Vyzorix-android`](https://github.com/Vyzorix/vyzorix-android),
which runs the Debian container on an unrooted phone and holds the single WebSocket
this server speaks to. The shared manifest schema (`vyzorix-spec`) completes the set.

## The two CLIs

There are two, and the names matter:

- **The Vyzorix CLI** — the device-side tool. It runs **on the phone**, inside the
  container, and turns the device's APIs into commands (`camera`, `battery`,
  `wboot`, …). It ships with the agent, not from here. When a user opens a
  terminal from the console, this is what they land in.
- **The Deploy CLI** (`vyzorix-cli`, `vyzorix login` / `vyzorix deploy`) — the
  user tool. It runs **on your machine or in CI**, validates a `vyzorix.toml`
  manifest against this server's schema, and pushes it to a device.

## The terminal, and what a user may do

A terminal session is **scoped to the user**. When one is opened, this server
resolves the user's capability — their **role** intersected with the device's
**tier** and any scoped grant — and delivers it with the session, so the device
enforces it and the CLI shows it:

- the **identity** (user, name, email, org, role and its human label, expiry);
- the **API allowlist** the session may call.

The device's `DeviceAPICatalog` is the authority for what a session can reach: an
API absent from it is unreachable to every role, so it mirrors the device's whole
surface. `ResolveSessionCapability` composes the role's tags, the scoped engine,
and the tier gate; an empty resolution is a refusal, never a full grant.

## Self-hosting

You can run the server and the web console yourself today, straight from this
repository — one Go binary with SQLite, or Turso for a managed database. Docker
Compose, Render and bare-metal instructions are in the docs.

> **After launch, this repository goes closed source.** The `vyzorix-server`
> repository will become private once Vyzorix launches. If you want to self-host
> from source, clone or fork it while it is public; self-hosting the server and
> console will remain supported, but the source will no longer be open.

## Quick start

```bash
cd apps/api
make all      # install deps, build the Go binary and the frontend
make run      # start the server
```

The server listens on `PORT` (default `3000`). See `apps/api/Makefile` for every
target (`deps`, `build`, `test`, `lint`, `wire`, `dev`, ...).

Required environment variables (see `.env.example`):

- `DATABASE_URL` — SQLite path or Turso URL
- `JWT_SECRET`, `SESSION_SECRET` — 32+ characters each
- `SERVER_API_TOKEN` — protects `/healthz`
- at least one `API_KEY_*` — bootstrap API key
- `ALLOWED_ORIGINS` — your dashboard origin (empty means fail-closed)

## Layout

```
apps/
  api/              Go server (REST + GraphQL + WebSocket)
  VyzoriX_web/      React dashboard
packages/           Shared TypeScript packages
DOCUMENTATION/      Feature and operations documentation
```

## Documentation

New to the platform? Read the
[Platform Overview](./DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md) first — one page,
and everything else reads faster after it. The
[Platform Docs Index](./DOCUMENTATION/VYZORIX_DOCS_INDEX.md) groups every platform
document by task, and the
[Platform Glossary](./DOCUMENTATION/VYZORIX_GLOSSARY.md) defines the vocabulary.

| Platform | Documents |
|:-----|:----------|
| Start here | [Platform Overview](./DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md), [Docs Index](./DOCUMENTATION/VYZORIX_DOCS_INDEX.md), [Glossary](./DOCUMENTATION/VYZORIX_GLOSSARY.md) |
| Deploy | [Pipeline](./DOCUMENTATION/DEPLOY_PIPELINE.md), [Manifest Reference](./DOCUMENTATION/MANIFEST_REFERENCE.md), [Deploy CLI Reference](./DOCUMENTATION/CLI_REFERENCE.md), [Server API](./DOCUMENTATION/DEPLOY_SERVER_API.md), [Credentials](./DOCUMENTATION/DEPLOY_CREDENTIALS.md), [Secrets](./DOCUMENTATION/DEPLOY_SECRETS.md), [App Exposure](./DOCUMENTATION/APP_EXPOSURE.md) |
| Device | [Onboarding](./DOCUMENTATION/DEVICE_ONBOARDING.md), [APK & OTA](./DOCUMENTATION/APK_DISTRIBUTION.md), [Commands & Signing](./DOCUMENTATION/DEVICE_COMMANDS_AND_SIGNING.md), [Telemetry & Events](./DOCUMENTATION/TELEMETRY_AND_EVENTS.md) |
| Container | [Filesystem](./DOCUMENTATION/CONTAINER_FILESYSTEM.md), [Android APIs](./DOCUMENTATION/CONTAINER_ANDROID_APIS.md), [Terminal](./DOCUMENTATION/CONTAINER_TERMINAL.md), [App Runtime](./DOCUMENTATION/APP_RUNTIME.md) — the **Vyzorix CLI** (the device-side command tool the terminal lands you in) is documented in the device repo, `Vyzorix-android/doc/CLI.md`. |

The server's own operational documentation is indexed in
[DOCUMENTATION/README.md](./DOCUMENTATION/README.md).

| Area | Documents |
|:-----|:----------|
| Architecture | [ARCHITECTURE](./DOCUMENTATION/ARCHITECTURE.md), [GLOSSARY](./DOCUMENTATION/GLOSSARY.md) |
| API | [GRAPHQL_API](./DOCUMENTATION/GRAPHQL_API.md), [ERROR_CODES](./DOCUMENTATION/ERROR_CODES.md) |
| Auth & access | [AUTHENTICATION](./DOCUMENTATION/AUTHENTICATION.md), [API_KEYS](./DOCUMENTATION/API_KEYS.md), [ORGANIZATIONS](./DOCUMENTATION/ORGANIZATIONS.md), [SERVICE_ACCOUNTS](./DOCUMENTATION/SERVICE_ACCOUNTS.md) |
| Devices & commands | [DEVICES](./DOCUMENTATION/DEVICES.md), [COMMAND_EXECUTION](./DOCUMENTATION/COMMAND_EXECUTION.md), [RISK_AND_CONFIRMATION](./DOCUMENTATION/RISK_AND_CONFIRMATION.md) |
| Realtime | [REALTIME_COMMUNICATION](./DOCUMENTATION/REALTIME_COMMUNICATION.md), [WEBSOCKET_SYSTEM](./DOCUMENTATION/WEBSOCKET_SYSTEM.md), [LIVE_CHANNELS](./DOCUMENTATION/LIVE_CHANNELS.md) |
| Updates | [UPDATE_SYSTEM](./DOCUMENTATION/UPDATE_SYSTEM.md) |
| Operations | [DEPLOYMENT](./DOCUMENTATION/DEPLOYMENT.md), [SECURITY_HARDENING](./DOCUMENTATION/SECURITY_HARDENING.md), [METRICS](./DOCUMENTATION/METRICS.md), [BACKGROUND_WORKERS](./DOCUMENTATION/BACKGROUND_WORKERS.md) |
| Specs & setup | [SETUP-GUIDE](./SETUP-GUIDE.md), [Docker](./apps/api/README_DOCKER.md), [documents/](./documents/) |

## Contributing

`make lint` and `make test` (from `apps/api`) must pass before a change is
proposed. The CI gate runs `go build`, `go vet`, `golangci-lint`, `go test`, and
the OpenAPI/GraphQL drift checks.

## The Vyzorix ecosystem

Vyzorix is a self-hosted control plane for the Android devices you own: enrol a
small estate, run signed commands, stream telemetry and alerts, and ship apps
through an ARM64 build pipeline.

| Repository | What it does |
|:--|:--|
| [`vyzorix-server`](https://github.com/Vyzorix/vyzorix-server) | Server, REST + GraphQL API, web console, API client and UI kit. |
| [`vyzorix-cli`](https://github.com/Vyzorix/vyzorix-cli) | The `vyzorix` command: login, deploy, secrets, logs. |
| [`vyzorix-spec`](https://github.com/Vyzorix/vyzorix-spec) | The `vyzorix.toml` manifest specification. |
| [`vyzorix-builder`](https://github.com/Vyzorix/vyzorix-builder) | Cross-compiles ARM64 artifacts and publishes them to an OCI registry. |
| [`vyzorix-android`](https://github.com/Vyzorix/vyzorix-android) | The Android agent, device runtime and app container. |

Start with the [platform overview](./DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md) and the
[documentation index](./DOCUMENTATION/README.md). Licensed under GPL-3.0.
