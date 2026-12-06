# Assets, releases and the updates page — plan

Status: proposal. Nothing here is implemented yet except where it says "exists".
Written 2026-12-05, after the GraphQL removal.

## What the member should get

One page that answers three questions about every artifact the fleet runs:

1. **What is there?** Every asset in the releases repo — the Android APK, the CLIs,
   the ADB client, the container runtime (docker/runsc), the rootfs tiers, the
   builder, the VFD engine — with version, architecture, size and SHA-256.
2. **What changed?** The changelog for that release, and the diff between the
   version on a device and the version in the release.
3. **Put it on the device.** One button per asset that pushes it into the device's
   container, with the SHA verified on the device before it is used.

Today the page is APK-only and the server keeps its own copy of what it found.

## What exists now (verified)

- **Releases repo:** `VinnsEdesigner/gz-_ASSETS` (public). Live tags and assets,
  fetched with `GET /repos/{owner}/{repo}/releases`:

  | tag | assets |
  |---|---|
  | `app-v0.2.9` | `vyzorix-app-v0.2.9-release-arm64.apk`, `version.json`, `SHA256SUMS` |
  | `app-v0.2.7` | APK + `vyzorix-cli-{arm64,x86_64}.tar.gz` + `SHA256SUMS` |
  | `runtime-assets-20261203` | `adb-{arm64,x86_64}`, `docker-{arm64,x86_64}`, `runsc-{arm64,x86_64}`, `debian-core-*`, `debian-extended-*`, `SHA256SUMS` |
  | `rootfs-v0.1.3` | `debian-core-{arm64,x86_64}`, `debian-extended-{arm64,x86_64}`, `SHA256SUMS` |
  | `vfd-v0.2.0` | `vfd-engine-{arm64,x86_64}`, `vfd-console`, `vfd-extractors-arm64`, `SHA256SUMS` |
  | `v0.1.2` | `layer3-{arm64,x86_64}`, `BUILD-{arm64,armeabi-v7a,x86_64}.md`, rootfs tiers |

  Every asset carries a `digest` field (`sha256:…`), so checksums do not need a
  separate fetch. `SHA256SUMS` is also published per release for the device side.
- **Server client (exists):** `internal/infrastructure/github`
  - `Client.FetchReleases` — releases + assets
  - `Client.FetchAssetChecksum(releaseTag, assetName)`
  - `Client.FetchAssetURL(filename)`
  - `SyncService.SyncFromGitHub` — **APK only** (`findAPKAsset`), writes
    `UpdateVersion` rows into SQLite.
- **Config (exists):** `GITHUB_RELEASE_REPO` + `GITHUB_RELEASE_TOKEN`, owner
  hard-coded as `VinnsEdesigner` in three call sites.
- **Device side (exists):** `RootfsBootstrap.ensureInstalled/ensureExtended/
  ensureVyzorixCli` already download from the release and verify
  `ProotLauncher.isReady`; the bridge exposes `shell`/`docker`/`container_status`
  provisioning commands that a member can already trigger.

## Server requirements

### 1. Read the releases live; stop persisting a copy

- New application service `internal/application/assets`:
  - `List(ctx, filter)` → `[]Release` straight from GitHub, mapped to the wire
    DTO. No DB write.
  - `Get(ctx, tag)` → one release with its assets and changelog.
  - In-memory cache keyed by ETag/`If-None-Match`, TTL ~60s, so a page refresh
    does not burn the 60-req/hour anonymous limit. `GITHUB_RELEASE_TOKEN` lifts it
    to 5 000/hour.
- Keep `SyncService` only for the **device-facing** version manifest the updater
  already polls; it is not the source of truth for the page.
- Classify each asset deterministically (name → kind + arch), so the UI never
  hard-codes filenames:

  | kind | match |
  |---|---|
  | `apk` | `*.apk` |
  | `cli` | `vyzorix-cli-*` |
  | `adb` | `adb-*` |
  | `docker` | `docker-*` |
  | `runsc` | `runsc-*` |
  | `rootfs-core` | `debian-core-*` |
  | `rootfs-extended` | `debian-extended-*` |
  | `builder` | `layer3-*` |
  | `vfd` | `vfd-*` |
  | `manifest` | `version.json`, `SHA256SUMS`, `BUILD-*.md` |

  Unknown names still list, under `kind: "other"` — the page must never hide an
  asset because a naming convention changed.

### 2. Endpoints

| method + path | purpose |
|---|---|
| `GET /v1/assets` | all releases, newest first, each with `tag`, `name`, `body` (changelog), `published_at`, `prerelease`, `assets[]` (`name`, `kind`, `arch`, `size`, `sha256`, `download_url`, `content_type`) |
| `GET /v1/assets/:tag` | one release (changelog + assets), for the detail drawer |
| `POST /v1/devices/:imei/assets/install` | body `{tag, asset, verifySha: true}`; resolves the URL + digest server-side, dispatches a device command that downloads into the container, verifies the digest and reports `installed`/`failed` |

- Scopes: `assets:read` for the two GETs (a new fixed role `assets:reader`,
  added to the catalog like every other group); `devices:write` for install.
- The install endpoint must **not** proxy the bytes: the device already knows how
  to download, and routing a 110 MB rootfs through the API would be wasteful and
  would break the audit trail (the device reports what it installed).

### 3. Device command (new)

`ASSET_INSTALL` in `apps/api/internal/domain/command`: `{kind, arch, url, sha256,
target}` where `target` is `container` for rootfs/cli/adb/docker/runsc/builder and
`app` for the APK (handled by the existing update flow). The Android agent already
has `RootfsBootstrap` and `ProotLauncher`; this reuses them and adds the digest
check the bridge does not do today.

### 4. Config hygiene

- Accept `GITHUB_RELEASE_REPO` as `owner/repo` (default
  `VinnsEdesigner/gz-_ASSETS`), instead of an owner constant in three places.
- Document both variables in `.env.example`; the repo is public, so the token is
  optional and only raises the rate limit.

## Client layout

A single **Assets** page (replaces the updates page), designed to read like a
release console rather than an "update" form.

```
┌ Assets ─────────────────────────────────────────────────────────────────────┐
│ [All] [App] [CLI] [Container runtime] [Rootfs] [Builder] [VFD]   ⌕ search    │
│ arch: [any] [arm64] [x86_64]        channel: [stable] [prerelease]  ⟳ refresh│
├─────────────────────────────────────────────────────────────────────────────┤
│ app-v0.2.9 · stable · 13 Nov 2026                                    ⋯      │
│  ┌ APK ───────────────────────────────────────────────────────────────────┐  │
│  │ vyzorix-app-v0.2.9-release-arm64.apk   arm64   69.9 MB               │  │
│  │ sha256 efb318dd…9cd303b  ⧉      2 devices behind · 14 up to date      │  │
│  │ [ Push to container ]  [ Changelog ]                                  │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
│ runtime-assets-20261203 · stable · 3 Dec 2026                               │
│  ┌ ADB ───────────────┐ ┌ Docker ────────────┐ ┌ runsc ─────────────┐      │
│  │ adb-arm64  9.1 MB  │ │ docker-arm64 41.7  │ │ runsc-arm64 13.9   │      │
│  │ sha256 425ca8…      │ │ sha256 58913e…     │ │ sha256 06a9b6…     │      │
│  │ [Push] [Changelog]  │ │ [Push] [Changelog] │ │ [Push] [Changelog] │      │
│  └─────────────────────┘ └────────────────────┘ └────────────────────┘      │
└─────────────────────────────────────────────────────────────────────────────┘
```

- **Grouping:** one section per release, newest first; inside it, one card per
  asset with the kind as the card's eyebrow. The kind is the unit a member thinks
  in ("the ADB client"), not the file name.
- **Row anatomy:** name, arch chip, size, short SHA with a copy button, adoption
  ("2 devices behind"), then the two actions.
- **Push flow:** `Push to container` opens a small sheet — target device (default:
  the device you are on, if the page is device-scoped), target (`container`),
  the SHA it will verify, and a warning when the asset arch does not match the
  device. Confirm → optimistic "installing…" chip on the card, driven by the
  device's command result over the existing command status stream.
- **Changelog:** a drawer, not a modal — release body rendered as markdown, plus a
  "what changed since what is on the device" section listing the version delta
  (`app-v0.2.7 → app-v0.2.9`) and the asset digest change.
- **States:** skeleton rows while the first fetch runs; a "releases repo
  unreachable" banner with the last successful fetch time (the cache means this is
  a soft failure, not an empty page); a `prerelease` chip that is visually
  distinct from `stable`.
- **What it deliberately does not do:** no upload form, no per-device matrix grid,
  no scheduling. Those are separate surfaces; this page is read + push.
- **Reuse:** the existing `Card`, `Tag`, `Badge`, `Combobox`, `Modal` and
  `Drawer` primitives from `@vyzorix/ui`; the page should look like the rest of
  the console, not like a new app.

## Rollout

1. Server: assets service + `GET /v1/assets` (read-only). Verify against
   `gz-_ASSETS` in a test that hits the live API behind an env flag, and a unit
   test with a recorded payload.
2. Client: the page above, read-only, behind the existing updates nav entry.
3. Server + device: `ASSET_INSTALL` command and the push button.
4. Remove the APK-only `SyncService` path from the page (keep it for the updater
   manifest).

## Decisions (2026-12-05)

1. **Per-device installed state — yes.** Add `GET /v1/devices/:imei/assets`,
   backed by a device-reported table (`device_assets`: `device_id`, `kind`, `name`,
   `version`, `sha256`, `arch`, `installed_at`, `state`). The device reports what it
   installed as part of the install command result, so the page can compute
   "N devices behind" per asset without guessing from command history. Scoped
   `assets:read`, and org-scoped like every other device route.
2. **The per-asset `digest` is authoritative.** `SHA256SUMS` is still verified
   inside the release when present (it is the publisher's own cross-check), but the
   value the page shows, the value the device verifies and the value stored in
   `device_assets` are the GitHub asset `digest`. A mismatch between the two is
   treated as a broken release and blocks the install with that reason, rather than
   silently preferring one.

3. **The page shows what is installed and what version.** `GET /v1/devices/:imei/assets`
   is the read side of decision 1; the assets page joins it with the release list so
   each card says "installed: v0.2.7 (healthy)" / "update available: v0.2.9" /
   "not installed", and the header summarises the device's current versions per kind.
4. **A healthy copy is never downloaded again.** The device checks its own state
   before any bytes move: same kind, same `sha256`, and the artifact verifies →
   the install is skipped and reported as `already installed`, not re-downloaded.
   A file that is present but fails its checksum is *not* healthy and is re-fetched;
   a different `sha256` is an update and downloads. This is the device-side rule in
   `AssetInstallRunner` (`CHECKING` → `SKIPPED`), so it holds even if the console
   asks twice or a reconnect re-sends the command.
