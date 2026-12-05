---
title: "Building Vyzorix in public: a self-hosted control plane for Android devices"
published: false
description: "How a Go server, a vyzorix.toml manifest, an ARM64 builder and an Android agent fit together — and what is left before the January 2027 console launch."
tags: go, android, devops, opensource
canonical_url: https://vyzorix.com/blog/building-in-public
---

# Building Vyzorix in public: a self-hosted control plane for Android devices

Most "device estate" tools assume one of two things: that you will hand your devices to a
vendor cloud, or that you only need to see a map with some pins on it. Vyzorix is built for the
third case — one to five Android phones you physically own, running software you deploy, managed
from a server you run. It is a personal lab or home server, not production infrastructure.

This is the architecture we are building in public, and the pieces that are already in the
repository before the web console ships in January 2027.

## The problem: an estate is four problems wearing one coat

A device estate is not a dashboard. It is:

1. **Identity** — which devices are ours, who approved them, and what may each one run?
2. **Control** — how do we ask a device to do something without letting anyone who can reach the
   API impersonate us?
3. **Observation** — what is each device doing, and when should a human be woken up?
4. **Delivery** — how does new software reach the device without a per-project snowflake script?

Vyzorix treats those as four layers, with one manifest as the contract between them.

## The contract: `vyzorix.toml`

A deploy starts with a manifest. It declares the app, its runtime, the assets it needs and the
architecture it targets. It is deliberately boring:

```toml
[app]
name = "estate-agent"
version = "1.4.0"

[runtime]
kind = "binary"
entrypoint = "/opt/estate-agent/run"

[[assets]]
path = "bin/estate-agent"
kind = "binary"
arch = "arm64"
```

The manifest is the source of truth for the CLI, the builder and the server. If a value is not in
the manifest, it does not exist. That constraint is what lets the pipeline stay small: there is no
second place where "what should run on this device" is defined.

## The pipeline: CLI → builder → OCI → rollout

The CLI is a Go binary. It logs in, reads the manifest, asks the builder for an artifact, and
hands the result to the server.

The builder is a separate C++17 process. That sounds like overkill until you remember what
"build for Android" actually means outside an app store: cross-compile for aarch64, match the
device's glibc floor, resolve the shared-library closure, produce a deterministic tarball, compute
the digest, publish it somewhere the device can reach, and render the manifest from that digest.
Every one of those steps fails *on the device* if you get it subtly wrong. Keeping the producer
in one tested process is cheaper than debugging five shell scripts on a phone.

The output is an OCI artifact referenced by digest. The server records the digest and tells the
device to pull it. No mutable "latest" URL, no silent drift.

## The server: one binary, two databases

The server is a Go service with a REST API, a GraphQL endpoint and a WebSocket hub. It stores
state in SQLite for a single-node install, or Turso when you need a managed database. It runs as
one binary behind a reverse proxy, or in Docker Compose.

Two decisions matter more than the rest:

**Commands are signed per device.** The server keeps a per-device secret, signs each command
frame, and the device verifies it before acting. High-risk commands — a wipe, a reboot, a
credential rotation — additionally require a confirmation token, MFA or a fresh step-up proof.
The API being reachable is not the same as the API being trusted.

**Authorisation is resource-scoped, not role-scoped.** Roles are cumulative defaults; a grant can
widen a role for one resource and one scope. A member can hold `devices.read` on the whole
organisation and `devices.shell.write` on one device. Every change lands in an access audit.

## The device side

The Android agent is deliberately thin. It registers through an inbox approval flow, receives
signed commands over a WebSocket (with FCM as a wake-up path when it is offline), reports
telemetry, and runs the app container. It does not decide what to run; it verifies what it was
told and reports back.

The telemetry frame is larger than a demo needs — CPU, memory, app and native heap, battery,
thermal zones, network, container network, storage, GC, PSS, threads, Wi-Fi identity, location —
because the interesting failures are rarely "is it on?". They are "which device is thermally
throttling, which one is filling its disk, which class is dropping off the network at 2am".

## What is left

The web console. It is a React + TanStack application and it ships in January 2027. The routing
is already shaped for launch:

- `/` is a public, server-rendered landing page (crawlers cannot index a login screen).
- `/login` is the sign-in page.
- `/app/*` is the authenticated console.

The console is not a separate product with a separate API. It is another client of the same
server, the same permission evaluator and the same audit trail as the CLI.

## Why build in public

Because the hard part is not the demo. It is the operational surface: what happens when a rollout
fails halfway, when a device is offline for six days, when a member leaves and their tokens must
keep working, when an alert fires at 3am and the on-call schedule says it is someone else's turn.
Those are the parts we want to show, test and argue about in the open.

The code is GPL-3.0. The server, CLI, manifest spec, ARM64 builder and Android agent are in the
[Vyzorix GitHub organisation](https://github.com/Vyzorix). You can self-host the server and console
today; note that the `vyzorix-server` repository becomes private after launch. If you run Android
phones you own, the
[platform overview](https://github.com/Vyzorix/vyzorix-server/blob/main/DOCUMENTATION/VYZORIX_PLATFORM_OVERVIEW.md)
is the fastest way in.

*Follow the build: [github.com/vyzorix](https://github.com/Vyzorix). The console launches in
January 2027.*
