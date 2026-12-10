# Terminal & Files — contract targets of requirements

**Status:** contract; remote terminal complete, Phase 2 file manager complete,
and local mode shipped as a device loopback data plane the **cloud-hosted
console** connects to directly. The device serves the data plane only; it never
serves the SPA. Local-mode revocation and offline audit buffering are closed
(§6.9); the PWA/service-worker half of R-L-10 is superseded because the console
is not served by the device. The only remaining target is the future per-app
screen streams — a different surface, which will reuse the same loopback port.
This document is the acceptance target for the
browser console's **Terminal** page (session, files, recordings, access & limits)
and for **local / offline mode**.
**Design source:** the shipped console chrome and the runtime tokens in
`packages/ui/src/theme` (the old `web/mocks/console/` reference mock was deleted as
superseded).
**Existing server:** `apps/api/internal/ws/pty_*.go`,
`apps/api/internal/api/handlers/websocket/pty_*.go`,
`apps/api/internal/api/server_routes.go` (`/v1/dashboard/device/:imei/terminal`).
**Existing device:** `Vyzorix-android/cloud-connector/.../terminal/TerminalRelay.kt`,
`cloud/PtyFrame.kt`, `android-core/.../capability/PtyBroker.kt`,
`android-core/.../bridge/apis/SessionApi.kt`, `container/ProotLauncher.kt`.
**Related:** `CONTAINER_TERMINAL.md`, `CONTAINER_FILESYSTEM.md`, `APP_EXPOSURE.md`,
`WEBSOCKET_SYSTEM.md`, `Vyzorix-android/doc/DEVICE_FILESYSTEM_ACCESS.md`,
`Vyzorix-android/doc/ANDROID_SERVICE_ARCHITECTURE.md` §11,
`Vyzorix-android/doc/LAYER_3_REQUIREMENTS.md` §4.4–4.5.

---

## 0. The one-paragraph version

The terminal data plane is already built and sound (binary PTY frames, detach/reattach,
credit window, recording), but **there is no browser path to it** and **no filesystem
service at all**. The mock fixes the *layout*; this document fixes the *contract*. The
core architectural recommendation is to **split the control plane from the data plane**:
authorization, session lifecycle, audit and recording stay on the server (authoritative,
online); PTY bytes and file bytes travel **directly over loopback** when the browser is on
the same phone as the container, and over the server relay otherwise. Offline mode is
that same local data plane running under a **server-signed, time-boxed lease** that is
minted online and expires on wall clock even with no network. The file manager must be a
view of *the container's proot namespace and nothing else*, produced by the **same path
resolver the shell uses**, so the two cannot disagree.

---

## 1. Current state (grounded gap analysis)

| Area | Exists today | Missing / broken |
|:--|:--|:--|
| Server PTY frames | `pty_frame.go` (channel/type/len, session prefix, OPEN+identity) | — |
| Server session model | `pty_registry.go` (4/device, credit 64, TTL 2h, client-UUID validation), `pty_relay.go`, `pty_recorder.go` (asciinema v2, 50 MiB, 7 d) | — |
| Server user WS | `pty_user.go` at `GET /v1/dashboard/device/:imei/terminal`; idle 15 m; outbox 256; ping 30 s/pong 70 s | **No browser-reachable upgrade path** through `apps/proxy-server` (it forwards only `/v1/device/:id/stream`) and Vite has no `ws: true`. |
| Server recordings | `GET /v1/dashboard/device/:imei/recordings/:sessionId` (gated `devices.shell.write`) | No **list** endpoint for a device's recordings. |
| Client route | `apps/VyzoriX_web/src/routes/app/terminal/index.tsx` renders `EmptyState("Terminal is being built.")`; nav already has `session/files/recordings/limits` | No terminal engine, no frame codec, no WS client, no files UI. |
| Device PTY | `TerminalRelay.kt` (detach/reattach, bounded buffer, TTL 10 m), `PtyBroker`, `NativePty`, `SessionApi` | — |
| Device filesystem | `ProotLauncher.binds()` (closed world), `/sdcard`, `/home/apps`, overlay, `/android/*` | **No list/stat/read/write API** anywhere. `Storage*` APIs are capacity/stat only. |
| Device local serving | `supervisor` control socket (`/home/apps/supervisor.sock`); architecture defines mode 1 "same phone, no network → `--bind 127.0.0.1` → Chrome" | **No local HTTP/WS server**; no local console; no `http_proxy.c` in the supervisor yet. |
| PWA / offline | `apps/VyzoriX_web/public/sw.js` handles **push only** | No app-shell precache, no web manifest, no offline navigation fallback. |
| Contract DTOs | CUE → swag → openapi3 → zod → orval pipeline | No `terminal.cue`; no generated SDK/RQ hooks for terminal or files. |
| Capabilities | `devices.shell.read/write/delete`; device surface key `terminal` | No filesystem action set (decision D1). Mock's `shell.execute` is a **label**; the real action is `devices.shell.write`. |

> **Capability truth:** the mock shows `shell.execute`. The server's real action is
> `devices.shell.write` (`ActionDevicesShellWrite = "devices.shell.write"`), with
> `devices.shell.read` for viewing recordings and `devices.shell.delete` for reaping.
> The `terminal` device surface (`device_surfaces.go`) already maps to these.

---

## 2. Design language (from the shipped console and `packages/ui/src/theme`)

The shipped console is the **visual** target. Everything below is layout/structure; the
data and security come from §3–§7.

### 2.1 Page shell

- Existing three-row chrome: top bar (menu + search) → breadcrumb bar → in-page tabs.
- Terminal page in-page tabs, in this order: **Session · Files · Recordings · Access &
  limits** (already in `ui/components/layout/app-nav.ts`).
- Dark neutral surface (`#0f0f0f`/`#171717`), rose 400–700 accent, Inter everywhere
  (including mono text), 8 px grid, radii 4/6/10.
- Badges are neutral pills; state is a small semantic **dot** (ok/warn/err/off), never a
  coloured fill.

### 2.2 Session tab (`app.js` `terminal()`)

- **Session bar:** horizontal tab strip, one tab per PTY session. Each tab: state dot,
  device short label, state word (`live`/`reattached`/`detached`), close `✕`.
  `+ New session` on the right (gated `devices.shell.write`).
- **Terminal window** (`.term`):
  - header: `user@vyzorix · <imei>`; actions **find, copy, clear, record, fullscreen**.
  - meta rows: Device/model/fw/imei, User/role; Grant, Tier, Expires, tmux name.
  - screen: monospace buffer with a hidden textarea for IME/keyboard.
  - detached overlay: "Session detached" + tmux name + **Reconnect**.
  - on-screen keybar: `Ctrl Alt Esc Tab ⇧Tab | ↑ ↓ ← → | Home End PgUp PgDn |
    | ~ / - | ^C ^D ^L ^Z`.
  - status footer: state, tmux, grant, idle, recording, `cols×rows`.
- **Access & limits tab:** three stat panels (Idle timeout 15 m, Session TTL 2 h, Output
  outbox 256) + four notes (access = `shell.execute`/`devices.shell.write`; detach; two
  persistence layers relay + tmux; PTY allocated on the device).

### 2.3 Files tab (`app.js` `fm*` helpers, `styles.css` `.fm`)

- Two-pane grid: **left tree 280 px** + right main; collapses to a drawer/bottom sheet
  on phones (`mobile.css`).
- Tree: header "Container filesystem · proot /"; expandable folders with a rotating
  caret; node tags for `bind`, `writable`, `read-only`, `secrets`, `rootfs`.
- Main: breadcrumb pathbar (`/ › sdcard › …`) + note; table columns **Name · Type ·
  Size · Permissions · actions** (`Open`, `Download` for files); footer note for the
  current directory.
- On phones the table becomes stacked cards (`mobile.js` `labelTables`).

### 2.4 Recordings tab

Table: Recording · Session · Device · Operator · Duration · Size · State · `Play` /
`Download`. A recording is as sensitive as the terminal (same gate).

### 2.5 Mobile

Viewport lock, 44 px touch targets, ≥16 px inputs (no iOS zoom), bottom sheets for
context/menus, nav full-screen. The terminal keybar is essential on phones.

---

## 3. Actors, capabilities, and authorization

| Actor | What it is |
|:--|:--|
| **Member** | Authenticated org member; role decides actions. |
| **Browser** | The console SPA (cloud origin or device loopback origin). |
| **Server** | Control plane: authorizes, mints session IDs/grants, audits, records. |
| **Device (Layer 1)** | Owns the PTY master fd and the container's filesystem view. |

**Capability model (server-authoritative).**

| Operation | Action | Surface |
|:--|:--|:--|
| Open terminal / start local mode | `devices.shell.write` + `PTY_SESSION_OPEN` risk gate (MFA + single-use confirmation token) | `terminal` |
| Read/list/download recordings | `devices.shell.write` today (same gate as the terminal; the `terminal` surface also exposes `devices.shell.read`) | `terminal` |
| Close/reap a session | `devices.shell.delete` | `terminal` |
| Browse/download container files | `devices.shell.read` (see D1) | `terminal` |
| Write/upload/mkdir/rename/delete files | `devices.shell.write` / `devices.shell.delete` | `terminal` |

**Why files reuse the shell actions:** a shell is already arbitrary read/write/delete
of the same namespace, so a filesystem grant narrower than the shell is not a real
boundary. Reusing the actions keeps one mental model and one gate. (If product wants a
separate "files" surface, see decision **D1**; the invariant is unchanged.)

**Per-member semantics (required).** The filesystem is the *device's container*
filesystem, not a per-user sandbox: every member who is authorized sees the **same
tree**. Authorization decides *which operations* a member may perform, never *which
files exist*. A viewer with `devices.shell.read` browses the identical tree read-only; a
member with `devices.shell.write` can mutate it. There is no per-member home directory
and no per-member view.

---

## 4. Terminal contract

### 4.1 Wire protocol (already implemented; the client must match it)

- Path: `GET /v1/dashboard/device/:imei/terminal` (session cookie; org-scoped; risk gate
  before upgrade). Optional `?confirmation_token=`.
- Binary frame: `[1B channel=0x01][1B type][2B big-endian length][payload]`.
  Types: `DATA=1 ACK=2 OPEN=3 CLOSE=4 RESIZE=5 ERROR=6`. Max payload 64 KiB.
- Session-prefixed payload: `[1B idLen][idLen bytes id][data…]`.
- OPEN payload: `[idLen][id][2B rows][2B cols][identity JSON]`.
- Client→server control (text JSON): `pty_open {sessionId, record}`,
  `pty_resize {sessionId, rows, cols}`, `pty_ack {sessionId, credits}`,
  `pty_close {sessionId, reason}`.
- Server→client control (text JSON): `pty_opened {sessionId}`,
  `pty_closed {sessionId, reason}`, `pty_error {sessionId, error}`.
- Identity (OPEN): `user, name, email, org, orgName, role, roleLabel, allowlist, tier,
  expiresAt`.

### 4.2 Requirements

| # | Requirement | Acceptance |
|:--|:--|:--|
| **R-T-1** | The browser must reach the terminal WS through the edge. `apps/proxy-server/vyzorix-proxy-websocket.cjs` forwards upgrades for `/v1/dashboard/device/:imei/terminal` (validating the proxy session cookie, rewriting Host, preserving Origin) in addition to `/v1/device/:id/stream`. Vite dev proxy sets `ws: true` for `/v1`. | Dev and prod: a browser connects and receives `pty_opened`. |
| **R-T-2** | The client uses a real terminal emulator (xterm.js or equivalent) that renders ANSI/UTF-8/wide chars; it is **not** a plain textarea. The mock's look (dark surface, mono) is the styling target. | `ls --color`, `htop`-style output, CJK/emoji render without corruption. |
| **R-T-3** | Keystrokes are sent as binary `DATA` frames; viewport changes send `RESIZE`; received data is acknowledged (`pty_ack` credits). | Typing latency is one frame; resizing reflows; credit window never starves. |
| **R-T-4** | Session IDs are client-generated UUIDs and **reused on reconnect**. A duplicate id for a different user/device is refused (already enforced server-side). | Reconnect re-binds the same shell; a guessed id from another user is rejected. |
| **R-T-5** | Reconnect is automatic with backoff; the UI shows `reattached` and flushes buffered output; a detached session shows the Reconnect overlay. | Kill the socket; the shell survives and output resumes on reconnect. |
| **R-T-6** | Multi-session tabs (≤4/device), one per session; closing a tab sends `pty_close`; a detached session is reaped after the TTL. | Four sessions max; closing reaps the shell; forgotten tabs expire. |
| **R-T-7** | The on-screen keybar sends keys soft keyboards cannot: `Ctrl`, `Alt`, `Esc`, `Tab`, `⇧Tab`, arrows, `Home`/`End`/`PgUp`/`PgDn`, the literal `pipe`/`tilde`/`slash`/`dash`, and `^C`/`^D`/`^L`/`^Z`. | Every key reaches the shell on a phone. |
| **R-T-8** | Recording is opt-in per session; a visible banner shows while recording; the cast is asciinema v2, bounded (50 MiB / 7 d), written server-side (output only). | Toggle records; banner visible; file replays; keystrokes are not in the cast. |
| **R-T-9** | Recordings list + play/download. Add `GET /v1/dashboard/device/:imei/recordings` (list) alongside the existing per-session fetch; keep the current `devices.shell.write` gate (a recording is as sensitive as the terminal) or relax view-only to `devices.shell.read` (decision). | Table populates; `Play` streams the cast; `Download` saves it. |
| **R-T-10** | Gating follows `/me/capabilities` via `DeviceSurfaceAction surface="terminal"`. No write capability ⇒ no New session; read capability ⇒ recordings visible. | A viewer sees no New session; an operator without shell write is denied. |
| **R-T-11** | Errors are surfaced distinctly: device offline, no capability, confirmation/MFA required, session limit reached, expired. | Each condition shows its own message and a recovery action. |
| **R-T-12** | Contract is generated: DTOs in `tooling/schema/terminal.cue`; handlers tagged `terminal`; SDK `generated/terminal/*`; RQ hooks `generated-rq/terminal/*`. No hand-written URLs in hooks. | `pnpm codegen` is clean; `use-terminal-*` consume generated functions. |

### 4.3 Server extensions required

1. Proxy upgrade forwarding for the terminal path (R-T-1).
2. Recordings **list** endpoint (R-T-9).
3. `terminal.cue` + generated types/hooks (R-T-12).
4. (Local mode) `POST /v1/dashboard/device/:imei/terminal/local-grant` — see §6.
5. (Shipped) grant revocation: `DELETE /v1/dashboard/device/:imei/terminal/local-grant/:grantId`
   records the revocation, pushes a `local_revoke` text frame to an online device,
   and answers the device's reconnect fetch. See §6.9.

### 4.4 Client targets

- `routes/app/terminal/index.tsx` becomes a real page with the four tabs.
- `ui/pages/terminal/{terminal-page,session-tab,files-tab,recordings-tab,limits-tab}.tsx`.
- `lib/terminal/frames.ts` — a byte-for-byte mirror of `pty_frame.go` (unit-tested
  against golden frames).
- `hooks/terminal/use-terminal-socket.ts` — connect, open, resize, ack, reconnect,
  close; `use-terminal-sessions.ts`; `use-recordings.ts`.
- A transport abstraction (§6.4) so the same engine talks to the server relay or the
  local loopback server.

---

## 5. File manager contract

### 5.1 The invariant (the whole point)

> **The file manager shows exactly the container's `proot` namespace and nothing else,
> and it is the same tree the shell walks.**

Both the shell and the file manager must resolve paths through **one shared
`ContainerPathResolver`** (the bind list from `ProotLauncher.binds()` plus the rootfs).
There must be a **conformance test** that, for a corpus of paths, asserts:

```
shell:  test -e "<path>" && test -d "<path>"   ⟺   FM: stat("<path>") == {exists, isDir}
```

and that a path outside the closed world (e.g. the app's private `files/secrets/`,
`files/recordings/`) is **unreachable from both**.

**Runtime alignment (runsc).** The supervisor is always proot. When the shell runs
under `runsc`, the sandbox root is the same tree the supervisor uses (the container
tier when that runtime is effective), and the exact `ProotLauncher.binds()` set is
mounted into it (`/home/apps`, `/sdcard`, `/android/*`, the overlay, `/etc/resolv.conf`,
`/tmp/android.sock`; `/dev`, `/proc`, `/sys` come from the runtime). The supervisor
and every shell are pinned to the rootfs chosen at service start, so a runtime change
takes effect on the next service start (`restartRequired`), never mid-run. The
conformance test asserts the root selection and the bind mapping over a path corpus.

### 5.2 Requirements

| # | Requirement | Acceptance |
|:--|:--|:--|
| **R-F-1** | The view is the container's `proot` namespace only: rootfs `/`, the overlay (`/usr/local`, `/opt`, `/etc/vyzorix`), `/home/apps`, `/sdcard`, `/android/*`, `/tmp`. Nothing under the host private tree (`files/`, `secrets/`, `recordings/`) is reachable. | Conformance test over a corpus; traversal attempts (`..`, absolute host paths) are rejected. |
| **R-F-2** | Merged-usr symlinks (`/bin → usr/bin`, `/sbin`, `/lib`) resolve exactly as the shell resolves them. | `/bin/bash` is readable; listing `/` shows the Debian layout. |
| **R-F-3** | The same tree is shown to every authorized member; capabilities gate operations, not the view (§3). | Two members with different roles see identical listings; only mutations differ. |
| **R-F-4** | Operations: `list`, `stat`, `read` (ranged/chunked), `write` (atomic), `mkdir`, `rename/move`, `delete` (recursive, confirmed), `upload` (chunked), `download` (streamed), `copy`. `chmod` optional. | Each op is exercised against the real container. |
| **R-F-5** | Large files never buffer whole in memory: ranged reads, chunked upload, streamed download, bounded server/device memory. | A 1 GiB file downloads/streams with flat memory. |
| **R-F-6** | Writes are atomic (write-temp-then-rename) and carry an mtime/size precondition so a concurrent change is reported, not silently lost. | Conflict returns a distinct error; no partial file is visible. |
| **R-F-7** | Pseudo-filesystems `/proc`, `/sys`, `/dev` are shown as nodes but are **not browsable/downloadable** (or read-only with hard limits) — see D4. | Attempting to browse `/proc` is refused with a clear reason. |
| **R-F-8** | Secrets: `/home/apps/<app>/.env` (0600), and any secret-flagged node, are shown with metadata and a `secrets` tag; content read/download requires `devices.shell.write` **and** an explicit confirm, and is audited. Bulk download of a secret is refused. | `.env` is tagged; download prompts; an audit event is written. |
| **R-F-9** | Every list/read/download/write/delete is audited (actor, path, op, result). | Audit rows appear for each op. |
| **R-F-10** | The file manager does not cache listings beyond a short TTL and refreshes on focus, so a file created in the shell appears in the FM and vice versa. | `touch` in the shell shows in the FM on refresh; FM create shows in the shell. |
| **R-F-11** | "Open in terminal" from a folder runs `cd <path>` in the active session. Terminal→FM cwd tracking is optional (requires OSC 7/prompt hook) — see D9. | Button `cd`s the active session. |
| **R-F-12** | On phones the tree becomes a drawer/bottom sheet and the table becomes stacked cards; 44 px targets. | Usable one-handed on a phone. |

### 5.3 Backend options (decision D2)

| Option | Where it runs | Exactness | Notes |
|:--|:--|:--|:--|
| **A (recommended)** | Extend the in-container `supervisor` control socket with `fs.list/stat/read/write/mkdir/rename/remove` ops (or a small `fs-agent` beside it). Layer 1 relays browser calls to it. | **Exact by construction** — the process lives in the container. | Reuses the supervisor's framed JSON control socket (`[4B len][1B type][payload]`). Add chunking for reads/writes. |
| **B** | Layer-1 `FilesService` using the shared `ContainerPathResolver`. | Exact only if the resolver perfectly mirrors proot (symlinks, binds, overlay). | Fastest (no container roundtrip), but risks drift; must be conformance-tested. |
| **C** | Over the PTY (`ls`, `cat`, `dd`). | Fragile; binary-unsafe; parsing. | **Rejected.** |

Recommendation: **A**. Option B is a permitted optimization only if profiling shows the
unix socket is a bottleneck (it will not be) and only behind the conformance test.

### 5.4 Server extensions required

- If the browser talks to the server (remote mode), a relay route for FS ops (or the
  same local-first path when on-device). At minimum, a capability-gated REST surface
  generated from `tooling/schema/files.cue`, or a WS/stream channel for large transfers.
- Audit events for FS ops.

### 5.5 Client targets

- `ui/pages/terminal/files-tab.tsx` — two-pane tree + listing (mock layout).
- `hooks/files/use-files.ts` — list/stat/read/write/mkdir/rename/delete/upload/download.
- Upload/download with progress; drag-drop; multi-select; keyboard nav.
- Binary-safe downloads (Blob/stream), not base64 in JSON for large files.

---

## 6. Local / offline mode (the roundtrip problem)

### 6.1 The problem, stated correctly

Today a keystroke goes **browser → cloud server → device → PTY**, and output goes
**PTY → device → cloud server → browser**. That is two WAN hops per keystroke, it needs
internet, and on a phone the radio is the least reliable link. The device is *already
holding the shell*; routing its bytes through the cloud adds latency and a failure mode
without adding safety.

The safety comes from **authorization and audit**, not from the bytes passing through
the server. So split them.

### 6.2 Control plane vs data plane (the recommendation)

| Plane | What | Where it lives |
|:--|:--|:--|
| **Control** | Identity, capability resolution, `PTY_SESSION_OPEN` gate (MFA + confirmation), session ID minting, audit, recording policy, revocation | **Server** (authoritative, online) |
| **Data** | PTY keystrokes/output, file list/read/write bytes | **Device loopback** when the browser is on the same phone; **server relay** otherwise |

This is the answer to "how do I avoid the roundtrips": you do not weaken the server, you
stop sending *bytes* through it. The server still says yes/no, still audits, still
records if asked; the terminal and files simply run on the loopback when they can.

### 6.3 Device-hosted console (the enabler)

> **Revision 2026-12-08:** the console is cloud-hosted and is not self-hostable, so
> the device-served-console requirement below is superseded. The shipped local mode
> is the reverse: the cloud console probes and connects to the device's loopback
> data plane at `127.0.0.1:8765` directly, under a server-signed lease. The proxy
> CSP allows that origin, and the local server answers the Private Network Access
> preflight. The device never serves the SPA, so the PWA/service-worker half of
> R-L-10 does not apply; the future per-app screen streams use the same port.

A service worker cannot control, and an HTTPS page cannot fetch, `http://127.0.0.1`
(mixed content; cross-origin). Therefore **local mode requires the console to be served
from the device's own loopback origin**. This is already the platform's intended mode —
`APP_EXPOSURE.md` §3: *"a web console served by the device … `127.0.0.1` is a secure
context, so a service worker and an install prompt work without TLS"*; and
`ANDROID_SERVICE_ARCHITECTURE.md` §11.1: *"same phone, no network → `--bind 127.0.0.1` →
Chrome"*.

So the device runs a **local HTTP/WS server** bound to `127.0.0.1` that serves:

- the console SPA + `manifest.webmanifest` + service worker (same build as the cloud
  console), and
- the local data-plane APIs: terminal WS (same frame protocol) and files REST/WS.

Two implementation choices (D3/D6):

1. **Layer-1 server** (recommended for v1): the Android app runs a small HTTP/WS server
   in-process, drives `PtyBroker` directly, and relays FS ops to the in-container
   supervisor (§5.3 A). The SPA is embedded in the APK (or synced+verified when online).
2. **In-container server** (supervisor `http_proxy`, mode 1): the console is an app in
   the container. It must obtain a bridge token to drive the PTY via `android-bin`, which
   is extra plumbing; the supervisor also has no `http_proxy.c` yet.

### 6.4 Transport selection (client)

| Mode | When | Data path | Auth |
|:--|:--|:--|:--|
| `remote` | Browser not on the device, or no local server | WS/REST to server → device | session cookie |
| `local` | Browser on device, local server up, online | WS/REST to `127.0.0.1` | local grant cookie |
| `local-offline` | Browser on device, no network, grant unexpired | WS/REST to `127.0.0.1` | local grant cookie |

Selection is **capability probing, not user-agent sniffing**: the console probes
`GET http://127.0.0.1:<port>/__local/health` and uses local mode only when it answers.
The probe is a hint, never an authorization: the loopback server refuses any request
that does not carry a valid signed lease, so a browser that guesses wrong gains nothing.

> **Revision 2026-12-08:** the shipped console *is* cloud-origin and does probe
> `127.0.0.1`. That works because the proxy CSP allows the loopback origin and the
> local server answers the Private Network Access preflight (`Access-Control-Allow-
> Private-Network: true`, `Vary: Origin`). Earlier revisions of this section assumed a
> device-served SPA, which is no longer the design.

The same terminal frame codec and the same FS operation shapes are used in every mode,
so the client has **one engine**.

### 6.5 The local grant (lease)

The local data plane must not become an authorization bypass. It runs under a
**server-signed, time-boxed lease** minted online:

```
LocalGrant {
  grantId, userId, orgId, deviceId,
  allowlist[], tier,            // resolved capability (same as PTY OPEN identity)
  mode: "local" | "local-offline",
  recordingRequired: bool,
  issuedAt, expiresAt,          // absolute; counts wall clock offline
  idleExpiresAt,
  nonce,
  signature                     // Ed25519, server key; public key baked in the app
}
```

**Flow (online):**

1. Browser calls `POST /v1/dashboard/device/:imei/terminal/local-grant`
   `{ ttlSeconds }` (capped, e.g. ≤ 24 h). The server runs the **same**
   `PTY_SESSION_OPEN` gate (MFA + single-use confirmation) and mints the grant.
2. The grant reaches the device (server → device WS control frame `LOCAL_GRANT`, and/or
   the browser posts it to the loopback server). The device **verifies the signature and
   expiry** and enables the local server.
3. The browser opens the local console URL with a **one-time bootstrap token**; the local
   server exchanges it for an HttpOnly `SameSite=Strict` cookie and the token is removed
   from history.
4. Data flows over loopback. Audit/lifecycle events stream to the server (buffered when
   offline, flushed on reconnect). Recording, if required, is written locally and
   uploaded.

**Offline:** the grant's `expiresAt`/`idleExpiresAt` are enforced by the **local server**
(not only the browser). When it expires, the local server returns 401, closes sessions,
and the UI says "reconnect to continue". On reconnect the grant is refreshed or local
mode stays off.

**Revocation and audit (shipped, §6.9):** an operator can end a lease early. The
server records the revocation, pushes `local_revoke` to a device that is online,
and answers the device's reconnect fetch for a device that was not. Separately, the
device buffers local session and file events on disk and flushes them on reconnect,
so an offline action still reaches the audit trail.

### 6.6 Requirements

| # | Requirement | Acceptance |
|:--|:--|:--|
| **R-L-1** | Local mode requires the console to be served from the device loopback origin; the cloud SPA never attempts `127.0.0.1`. | Cloud origin has no local fetch; local origin works offline. |
| **R-L-2** | The local server binds **`127.0.0.1` only**; a non-loopback bind is refused without a token, and the console's local server never binds non-loopback. | Socket is unreachable from another interface; `0.0.0.0` refused. |
| **R-L-3** | A local grant is required to serve any data-plane request. It is signature-verified against a baked-in public key, bound to `deviceId`/`userId`/`orgId`, and rejected when expired. | Forged/expired/mismatched grants are refused. |
| **R-L-4** | Expiry counts **wall clock while offline**. The local server enforces `expiresAt` and `idleExpiresAt` independently of the browser; clock-skew is bounded (server-issued time + monotonic elapsed). | Set the device clock forward/backward; the grant still expires correctly. |
| **R-L-5** | When online, the server can revoke a grant/session and the local server drops it immediately. | Revoke → local session closes within one control round-trip. |
| **R-L-6** | The local server enforces the same limits as the server: ≤4 sessions/device, idle 15 m, absolute TTL, credit window 64, output outbox 256. | Same numbers observed in local mode. |
| **R-L-7** | The local data plane uses the **same** PTY frame protocol and the **same** FS operation shapes as remote mode. | One client engine; identical behavior. |
| **R-L-8** | The local server enforces the **same closed-world filesystem** as the shell; it never exposes `files/`, `secrets/`, `recordings/`. | Conformance test in local mode too. |
| **R-L-9** | Auth on the loopback server: HttpOnly `SameSite=Strict` cookie, CSRF double-submit, `Origin` must equal the local origin, per-grant rate limits, one-time bootstrap token. | CSRF/Origin failures are refused; token is single-use. |
| **R-L-10** | ~~The console is an installable PWA~~ **Superseded:** the console is cloud-hosted and is never served by the device, so there is no device-origin service worker to install. The data-plane origin is `http://127.0.0.1:8765` and only the data-plane APIs are served there. | No PWA half required; the loopback origin serves the data plane only. |
| **R-L-11** | Audit is preserved offline: local session lifecycle and FS mutations are buffered and flushed on reconnect; the server records `mode=local/offline`. | Offline actions appear in audit after reconnect. |
| **R-L-12** | Choosing a custom expiry is a user decision bounded by a server max; the chosen TTL is recorded in the audit event. | TTL > max is clamped; audit shows the TTL. |
| **R-T-13** | Console↔server traffic is **end-to-end encrypted** inside TLS: ephemeral
  ECDH authenticated by the server's published key (pinned on first use), AES-256-GCM
  per framed message, every request/response body and every terminal frame sealed,
  and no silent downgrade once a key is pinned. | A proxy that terminates TLS sees
  ciphertext; a pinned mismatch is refused; an unsealed request still works. |
| **R-L-13** | The loopback data plane is **end-to-end encrypted**: an ephemeral ECDH P-256 handshake authenticated by the device's registered key, AES-256-GCM per message, no plaintext data path, and no secret (not even the lease) on the wire in the clear. A lease whose key binding does not match the device is refused. | Plaintext data requests are refused; a tampered/replayed frame is dropped; a port hijacker cannot complete the handshake. |

### 6.7 Threat model (what local mode must survive)

| Threat | Mitigation |
|:--|:--|
| Another app/process on the phone hits the local port | Loopback-only + a lease that must be presented **inside** the sealed envelope; the port alone grants nothing. |
| A malicious page (another tab) drives the local API | `Origin` check on the plaintext endpoints, and the lease never leaves the encrypted channel; no CORS wildcard. |
| A process that binds `127.0.0.1:8765` before Vyzorix starts | The lease names the device key's fingerprint; the handshake signature must verify against it, so an impostor cannot answer and the console refuses to send anything. |
| A proxy or APM agent that terminates TLS in front of the API | The console<->server
  channel (§6.11): request and response bodies and every terminal frame are sealed
  end-to-end with the API process, so an intermediary carries ciphertext. |
| A substituted server key behind a proxy | The console pins the published key on
  first use and refuses a handshake signed by another; a pinned mismatch is fatal. |
| Passive observation of loopback (root, ADB, a privileged app) | AES-256-GCM over an ephemeral ECDH secret: keystrokes, shell output, file paths and file bytes are ciphertext. Recorded traffic cannot be decrypted later (the ephemeral keys are gone). |
| Stolen device, grant still valid | Bounded absolute TTL; revocation on next online; optional device unlock/biometric before opening local mode. |
| Clock manipulation to extend offline | Wall-clock expiry + monotonic elapsed + server-issued time; reject large backward jumps. |
| Replay of an old grant | `nonce` + `grantId`; server refuses reuse; local server stores consumed grant IDs. |
| Replay of a captured frame | Random 128-bit message id bound as additional data, with a bounded replay window per channel and direction. |
| Local mode used to escape `PTY_SESSION_OPEN` | Grant is minted only by the gated route; local server verifies the signature, not a client claim. |
| Filesystem escape | In-container service + shared resolver + conformance test (§5). |

### 6.8 What "same phone" detection should and should not be

- **Should:** the device app opens the local console URL (the browser is on the device by
  construction); the local SPA probes its own origin's health.
- **Should not:** user-agent sniffing, `navigator.platform`, screen size, or any client
  claim used for *authorization*. Detection is a UX hint; the grant is the authority.

### 6.9 Local revocation and offline audit (shipped)

Two gaps used to sit between "the lease is signed" and "the lease is safe to
hand out": a lease could not be ended early, and what happened on the loopback
data plane never reached the audit trail. Both are closed. Neither weakens the
lease model — the server still decides, the device still enforces.

**Revocation (R-L-5).** A lease is verified *on the device*, so the server cannot
delete it; it can only tell the device to stop honouring it. Two paths, because a
device may be offline at the moment of the revocation:

| Path | When | Shape |
|:--|:--|:--|
| Operator action | Console → server | `DELETE /v1/dashboard/device/:imei/terminal/local-grant/:grantId`, gated on `devices.shell.write` + the same terminal rate limit. Records the revocation, audits it, and returns `{grantId, revoked, pushed}`. |
| Live push | Device online | Server → device text frame `{"type":"local_revoke","grantId":…,"reason":…}` over the device socket. |
| Reconnect fetch | Device was offline | `GET /v1/device/:imei/terminal/local-revocations` (device-signed) returns `{revocations:[{grantId,deviceId,userId,revokedAt}]}`; the device applies them on every connect. |

Server side the revocations live in `hub.LocalGrantRevocations`, retained for
48 h — longer than the 24 h lease cap plus a day of margin, so a forgotten entry
can never resurrect a live lease.

Device side `LocalDataServer.revoke(grantId)` adds the id to a revoked set
(checked on **every** request, so a lingering socket cannot keep using it),
closes that lease's connections, and closes its sessions through the relay. The
console surfaces this as the **Revoke local access** action next to the `local`
badge; the pane then reconnects over the server relay.

**Offline audit (R-L-11).** The server is not in the local data path, so the
device is the only witness. It records every local event into
`LocalAuditQueue` — a bounded (512 events), on-disk JSON-lines buffer, oldest
dropped first — and `LocalAuditReporter` flushes it on reconnect:

- `POST /v1/device/:imei/terminal/local-audit` (device-signed) with
  `{events:[{kind,userId,sessionId?,grantId?,op,path?,reason?,recording?,mode,result,at}]}`.
- `kind` is `session` (`op` = `open`/`close`) or `file` (`op` = `list`, `stat`,
  `read`, `read-secret`, `write`, `mkdir`, `rename`, `copy`, `remove`).
- Events are discarded only after the server answers; a failed flush keeps them.
- `mode` is `local` when the device had a network and `local-offline` when it did
  not, which is the fact the buffer exists to preserve.

The server writes them with the same audit actions as the relayed path
(`pty_session_opened`/`closed`, `file_*`), adding `mode` (and `grant_id`, plus
`ttl_seconds` on a mint) to the metadata. An event with no `userId` is refused:
an audit row without an actor is worse than no row.

**What this does not do.** Revocation is not an offline kill switch: a device
that never reconnects keeps the lease until `expiresAt`, which is exactly why the
lease is time-boxed. And the PWA/service-worker half of R-L-10 is gone with the
device-served console; see §6.3.

### 6.10 The encrypted channel (R-L-13)

Loopback is not a private wire. A rooted device, ADB, or a privileged app can read
it, and the browser will not accept a self-signed certificate for
`http://127.0.0.1`, so TLS is not available. The channel is therefore encrypted
above the transport.

| Step | What happens |
|:--|:--|
| 1. Handshake | `POST /__local/handshake` with `{v, clientPub, nonce}` — the console's **ephemeral** P-256 key. No secret is sent. |
| 2. Proof | The device answers `{channelId, devicePub, deviceKey, signature, keyFingerprint}`, signing `vyzorix-local-channel-v1\|deviceId\|clientPub\|devicePub\|nonce` with its **hardware-backed identity key** (raw `r\|\|s`, which is what WebCrypto verifies). |
| 2. Pinning | The console checks `keyFingerprint` against the value **inside the signed lease** (and against the fingerprint of the key it was handed), then verifies the signature. A mismatch is fatal: local mode does not fall back to plaintext. |
| 3. Keys | ECDH(ephemeral, ephemeral) → HKDF-SHA256 → four AES-256 keys: `http c2s`, `http s2c`, `ws c2s`, `ws s2c`. One handshake serves both transports, and each has its own key pair and replay window. |
| 5. Data | Every message is `[version][16B messageId][12B nonce][ciphertext+tag]`, with `version\|\|direction\|\|messageId` as additional data. A repeated message id is refused. |
| 6. Authorization | The lease travels **inside** the first sealed message (`/__local/rpc`, and the `hello` frame on the socket). Nothing sensitive is ever on the wire in the clear — not the lease, not a path, not a byte of output. |

What stays plaintext: `/__local/health` (device id and a version, no data) and the
handshake itself (public keys, a nonce and a signature). Everything else — the
request line, the query, the body, the PTY frames, the control messages — is
sealed.

The lease is bound to the device key: the server puts
`deviceKeyFingerprint` (base64url SHA-256 of the SPKI DER) into the signed grant
payload, so a lease minted for another key is refused by the device *and*
unusable by the console. That is what stops a process that hijacks the port from
impersonating the device.

**Limits, stated plainly.** This cannot defend against a compromised device, and
it cannot defend against a server that actively mints a lease naming its own key
— the same limit a certificate authority has. It is not a replacement for the
lease: authorization is still the server's decision, checked on every request.

**What this does not do.** Revocation is not an offline kill switch: a device
that never reconnects keeps the lease until `expiresAt`, which is exactly why the
lease is time-boxed. And the PWA/service-worker half of R-L-10 is gone with the
device-served console; see §6.3.

### 6.11 The console↔server channel (R-T-13)

TLS protects the wire, but it ends at the first hop that terminates it: the
console's proxy, a reverse proxy, a load balancer, an APM agent. The same envelope
that protects the loopback data plane (§6.10) is therefore applied between the
browser and the API process itself, so every hop in between carries ciphertext.

| Step | What happens |
|:--|:--|
| 1. Handshake | `POST /v1/crypto/channel` with the console's **ephemeral** P-256 key and a nonce. The server answers with its own ephemeral key, its signing key (PEM + fingerprint), and a signature over `vyzorix-server-channel-v1\|clientPub\|serverPub\|nonce` (raw `r\|\|s`, the form WebCrypto verifies). |
| 2. Pinning | The console checks the fingerprint against the one it pinned in `localStorage` on first use, and against the key it was handed, then verifies the signature. A pinned key that no longer matches is **fatal**: the console refuses the channel rather than falling back. |
| 3. Keys | ECDH → HKDF-SHA256 → four AES-256-GCM keys (`http`/`ws` × each direction). One handshake serves both transports. |
| 4. Bodies | The console seals a request body into frames and labels it `application/vnd.vyzorix.sealed` with `X-Vyzorix-Channel` and `X-Vyzorix-Content-Type`; the server opens it **before** any middleware reads it, and seals the response body the same way. |
| 5. Socket | The terminal socket is opened with `?e2e=<channelId>` and every frame is sealed; the server seals its own frames and refuses a socket whose frames do not open. |

**What is sealed:** every request body and every response body, whatever its
content type (JSON, CSV, a recording cast, an avatar upload), and every terminal
socket frame — including keystrokes and shell output.

**What is not, and why:**

| Not sealed | Reason |
|:--|:--|
| The request line, URL and query | The server routes, authorizes, rate-limits and audits on them; sealing them would mean re-dispatching every request internally, a far larger change for metadata rather than data. |
| Headers (session cookie, CSRF, idempotency key) | They are credentials, not payloads, and TLS is what protects them. |
| The handshake itself | It carries only public keys, a nonce and a signature. |
| Server-sent event streams | They must flush incrementally; a sealed stream would need a per-event framing layer, and they are already gated and short-lived. |
| The device↔server leg | A different channel, between the device and the server (signed commands over WSS). Out of scope here. |

**Trust model.** The key is published over TLS and pinned on first use, like an
SSH host key. That stops a proxy from substituting its own key later, and it
survives a compromised intermediate hop. It cannot defend against a compromised
server, nor against the very first connection being intercepted — the same limits
a certificate authority has. `forgetPinnedServerKey()` exists for a deliberate
re-pin (a key rotation, or a development reset).

**Authorization is unchanged.** The channel is a transport, not a credential:
every request still carries its cookie, still passes the same scope checks, and is
still audited. A request with no channel header is served exactly as before, which
is what keeps an older console working against a newer server and vice versa.

**Failure policy.** A pinned key that does not match, a handshake that cannot be
verified, or a body that does not open is an error. There is no silent downgrade
once a key is pinned. With nothing pinned yet, a server that does not offer the
channel (404/503) simply means the console runs over TLS alone — the state every
deployment was in before this existed.

**Stale channels.** A ticket is honoured for 30 minutes. When one expires the
console drops it, handshakes again and retries the request **once**, so the caller
sees nothing. The server answers the refusal with the standard error envelope, so
if the retry also fails the console shows "the sealed channel is not established"
rather than a message guessed from the status code. An API **restart does not
invalidate anything** — the ticket is self-contained, so a tab that was open
before the restart keeps working.

**Multi-replica deployments.** The channel is stateless: the handshake returns the
four keys inside an **AES-256-GCM ticket**, sealed under a key every instance
derives from the shared signing key (`SERVER_SIGNING_KEY`). Any instance can open
any ticket, so a console can handshake with one replica and have its next request
served by another — no sticky sessions, no shared store. Each replica keeps a small
bounded cache of opened tickets purely to keep the replay window warm; losing it
(a restart) costs one decrypt.

Two consequences worth stating plainly:

- Instances must share the signing key. A ticket from an instance with a different
  key is refused, which is the correct answer for two different servers.
- Replay protection is per replica: a captured request could be replayed once
  against each instance. It is bounded by the number of replicas and by the
  ticket's 30-minute life, and authorization is still the session cookie on every
  request, so a replay is a duplicate call by an already-authenticated client
  rather than an impersonation.

---

## 7. Implementation targets (ordered)

### Phase 0 — make the remote terminal reachable (no new UX)

1. `apps/proxy-server/vyzorix-proxy-websocket.cjs`: forward terminal upgrades.
2. `apps/VyzoriX_web/vite.config.ts`: `ws: true` for `/v1`.
3. `tooling/schema/terminal.cue` + codegen; `lib/terminal/frames.ts` with golden-frame
   tests.

### Phase 1 — remote terminal UI (mock layout)

4. `routes/app/terminal/index.tsx` + `ui/pages/terminal/*` (session tab first).
5. `hooks/terminal/use-terminal-socket.ts` (open/resize/ack/reconnect/close).
6. Recordings list endpoint + `recordings-tab.tsx`.
7. `limits-tab.tsx` (static, from the server's real constants).

### Phase 2 — file manager (remote)

8. Backend per D2 (recommended: supervisor `fs.*` ops; Layer-1 relay).
9. `files.cue` + codegen; `hooks/files/use-files.ts`.
10. `files-tab.tsx` (tree + listing, upload/download, tags, mobile drawer).
11. Conformance test: shell vs FM over a path corpus.

### Phase 3 — local / offline

12. Loopback HTTP/WS data plane (D3/D6). The device serves the data-plane APIs only;
    the console is cloud-hosted and is not served by the device.
13. `LocalGrant` mint route + signature verify on device. **Shipped.**
14. Transport selection in the client (`remote`/`local`/`local-offline`). **Shipped.**
15. ~~PWA: manifest, icons, app-shell service worker, offline navigation.~~ **Dropped** —
    superseded by the cloud-hosted console (R-L-10).
16. Offline audit buffering + flush; grant revocation. **Shipped** (§6.9).
17. End-to-end encryption of the loopback channel (R-L-13). **Shipped** (§6.10).
18. End-to-end encryption of the console<->server channel (R-T-13). **Shipped** (§6.11).
19. Per-app screen streams — a separate surface, deferred; the loopback port is the
    intended carrier, and the encrypted channel is what they would run over.

---

## 8. Acceptance tests (the gate)

- **Frames:** encode/decode round-trip; oversize/undersize; session-header validation;
  golden bytes match `pty_frame.go`.
- **Sessions:** 4/device cap; duplicate id; reconnect reattach; idle/absolute expiry;
  credit window; recording cap.
- **Terminal UI:** ANSI/UTF-8 render; resize; keybar; reconnect overlay; capability
  gating; error states.
- **Files:** conformance (shell ⟺ FM); traversal rejection; merged-usr symlinks; large
  file streaming; atomic write + conflict; pseudo-fs refusal; secrets policy; audit.
- **Local grant:** signature verify; expiry offline (clock forward/back); Origin/cookie
  and loopback-only bind; grant minted only through the gated route.
- **Revocation (R-L-5):** a revoked grant is refused on the loopback even though its
  signature still verifies; a live session is closed; a revocation recorded while the
  device was offline reaches it on reconnect; a failed push does not lose it.
- **Offline audit (R-L-11):** a buffered session and file event reaches the audit trail
  after reconnect with `mode=local-offline`; a refused flush keeps the events; the
  buffer is bounded; an event with no actor is refused.
- **Encrypted channel (R-L-13):** HKDF matches RFC 5869; a DER signature converts to
  the raw form WebCrypto verifies; a handshake signature verifies against the leased
  key and fails against any other; a plaintext data request is refused; a tampered,
  replayed, reflected or cross-transport frame does not open; the lease and the path
  never appear in the bytes on the wire; a lease bound to another device key is
  refused by the device.
- **Console<->server channel (R-T-13):** the handshake verifies against the published
  key and fails against any other; a pinned mismatch refuses; a request body and its
  response round-trip sealed (including a multi-frame body); a replayed or tampered
  body does not open; an unsealed request still works; a 204 carries no body; a
  flushed stream is written through rather than sealed; the socket seals its frames.
- **Isolation:** local mode cannot read `files/secrets/` or `files/recordings/`; cloud
  origin cannot reach `127.0.0.1`.
- **PWA:** not applicable — the console is cloud-hosted and the device serves the data
  plane only (R-L-10 superseded).

---

## 9. Decisions needed

| # | Decision | Options | Recommendation |
|:--|:--|:--|:--|
| **D1** | Filesystem capability | reuse `devices.shell.*` / add `devices.files.*` | Reuse shell actions (a shell already implies them); add a `files` *surface* only if product wants separate gating. |
| **D2** | FS backend | in-container supervisor ops / Layer-1 resolver / PTY | In-container supervisor ops (exact by construction). |
| **D3** | Local mode in v1? | ship / defer | Ship Phase 3 after remote terminal + files; it is the answer to the roundtrip problem. |
| **D4** | Pseudo-fs exposure | hide / read-only with limits | Show as nodes, refuse browse/download. |
| **D5** | Secret content read/download | allow with confirm / refuse | Allow with `devices.shell.write` + explicit confirm + audit; refuse bulk. |
| **D6** | SPA distribution for local mode | embed in APK / sync+verify | **Obsolete:** the console is cloud-hosted, so nothing is distributed to the device; only the data plane runs there. |
| **D7** | Recordings list endpoint | add / derive from sessions | Add `GET …/recordings`. |
| **D8** | Terminal engine | xterm.js / custom | xterm.js (mature ANSI/UTF-8, addons for fit/search/serialize). |
| **D9** | Terminal→FM cwd sync | optional / required | Optional (OSC 7 / prompt hook); the invariant does not need it. |

---

## 10. Why this is the right shape (senior summary)

- **Do not move authorization to the device.** Keep the control plane on the server; move
  only the *bytes*. That is what removes the roundtrips without weakening the gate.
- **Offline is a lease, not a bypass.** A signed, time-boxed grant that expires on wall
  clock gives offline usability with a hard stop — exactly the model the user described,
  and the same shape as offline licenses.
- **Local mode is a cross-origin data plane, not a second console.** The console stays
  cloud-hosted and reaches `http://127.0.0.1:8765` under a signed lease; the loopback
  origin answers the Private Network Access preflight and serves the data-plane APIs
  only. That is why there is no device-served SPA and no service worker to install.
- **A lease needs an exit.** A signed lease that cannot be ended early is a bypass with
  a timer. Revocation is recorded server-side and delivered by push *and* on reconnect,
  so a lease ends the moment either side can say so.
- **Audit must survive the path it audits.** If the server is not in the data path, the
  device has to carry the events; a bounded on-disk buffer flushed on reconnect is what
  keeps an offline action visible without keeping the action online.
- **"Same filesystem" is an invariant, not a feature.** It is guaranteed only by running
  the filesystem service inside the container (or behind one shared resolver) and testing
  shell-vs-FM equivalence. Anything else will drift.
- **One protocol, one engine.** Local and remote share the PTY frame format and FS
  operation shapes, so there is one client to maintain and one thing to test.
