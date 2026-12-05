# Vyzorix

**A self-hosted control plane for the Android devices you own.**

Vyzorix enrols Android devices, runs signed commands, streams telemetry and logs, raises
alerts, and ships apps through a real build-and-deploy pipeline — on a server you run.
It is GPL-3.0, works with SQLite or Turso, and never requires a vendor cloud.

> **Status:** the server, CLI, ARM64 builder and Android agent are available now. The web
> console launches in **January 2027**.

---

## The ecosystem

| Repository | What it does | Stack |
|:--|:--|:--|
| [`vyzorix-server`](https://github.com/Vyzorix/vyzorix-server) | This hub: the Go server, REST + GraphQL API, React console, API client and UI kit. | Go, React, TypeScript |
| [`vyzorix-cli`](https://github.com/Vyzorix/vyzorix-cli) | The `vyzorix` command: login, deploy, secrets, logs, exit codes. | Go |
| [`vyzorix-spec`](https://github.com/Vyzorix/vyzorix-spec) | The `vyzorix.toml` manifest specification and validators. | CUE / JSON Schema |
| [`vyzorix-builder`](https://github.com/Vyzorix/vyzorix-builder) | Cross-compiles app artifacts for ARM64 and publishes them to an OCI registry. | C++17 |
| [`vyzorix-android`](https://github.com/Vyzorix/vyzorix-android) | The Android agent, device runtime and app container. | Kotlin / Android |

## How it fits together

```text
  vyzorix.toml            vyzorix CLI              vyzorix-builder
  (the manifest)  ──▶     (login, deploy)   ──▶    (ARM64 + OCI)
                                                        │
                                                        ▼
                                              Vyzorix server (Go)
                                       REST · GraphQL · WebSocket · SQLite/Turso
                                                        │
                              ┌─────────────────────────┼─────────────────────────┐
                              ▼                         ▼                         ▼
                       Android devices           Web console                Alerts & audit
                    (agent + app container)      (/app, Jan 2027)        telemetry · logs · paging
```

The manifest is the source of truth. The CLI talks to the server, the builder produces the
bytes the manifest references, and the server signs every command before a device acts on it.

## What it does

- **Fleet enrolment** — approve devices from an inbox, group and tag them, and keep per-device
  settings and alert thresholds in one place.
- **Signed commands** — every command is HMAC-signed per device. High-risk actions require a
  confirmation token, MFA or a fresh step-up proof.
- **Telemetry, logs and alerts** — CPU, memory, battery, thermal, network and storage samples
  feed dashboards, logs and org-scoped alert rules with silences, escalation and on-call.
- **A real deploy pipeline** — `vyzorix.toml` → CLI → ARM64 builder → OCI artifact → rollout,
  with credentials scoped to one device and secrets delivered over an encrypted channel.
- **Multi-tenant by default** — organisations, roles, resource-level grants, temporary
  elevations and a full access audit.
- **Self-hosted** — one Go binary with SQLite, or Turso for a managed database. Docker Compose,
  Render and bare-metal instructions are in the docs.

## Quick start

```bash
git clone https://github.com/Vyzorix/vyzorix-server.git
cd vyzorix-server
cp .env.example .env
docker compose up
```

The API listens on `http://localhost:3000`; the console is served at `/app` once it is live.
Until then, the REST API and the CLI are the supported surfaces.

## Documentation

- [Platform overview](DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md)
- [Architecture](DOCUMENTATION/ARCHITECTURE.md)
- [Deploy pipeline](DOCUMENTATION/DEPLOY_PIPELINE.md)
- [Manifest reference](DOCUMENTATION/MANIFEST_REFERENCE.md)
- [Authentication](DOCUMENTATION/AUTHENTICATION.md)
- [Alerting](DOCUMENTATION/ALERTING.md)
- [Documentation index](DOCUMENTATION/README.md)

## Security

Please do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md) for the
private reporting channel.

## License

GPL-3.0. See [LICENSE](LICENSE).
