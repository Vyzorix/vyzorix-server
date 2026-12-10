# Assets and installs

How the console's **Updates → Assets** tab works end to end: reading the release repo,
showing what a device has, and pushing an artifact to it.

This is the internal counterpart to the public page at
`https://vyzorix.github.io/documentation/assets/` (source: `Vyzorix/vyzorix`,
`docs/assets.md`). It is the design of record.

## The shape

```
release repo (GitHub)
   │  GET /repos/…/releases  (digest per asset)
   ▼
internal/application/assets ── classify kind + arch, cache 60s
   │
   ├─ GET /v1/assets, /v1/assets/:tag          (public read)
   │
   └─ POST /v1/device/:imei/assets/install      (user, signed)
          │  ASSET_INSTALL {kind,name,url,sha256,size,arch,version}
          ▼
       device: download → verify → place → report
          │  POST /v1/device/:imei/assets  (device-signed snapshot)
          ▼
       device_assets table ── GET /v1/device/:imei/assets (user read)
                                 │
                                 ▼
                         Assets tab joins release list + device state
```

The API never proxies asset bytes. The device downloads from the release itself, which
is the same path an OTA takes and the reason a 110 MB rootfs never travels through the
API.

## Endpoints

| Method + path | Auth | What it does |
|:--|:--|:--|
| `GET /v1/assets` | session/API key, `assets:read` | Every non-draft release, newest first, with `tag`, `name`, `body`, `published_at`, `prerelease`, `assets[]` (`name`, `kind`, `arch`, `size`, `sha256`, `download_url`, `content_type`) |
| `GET /v1/assets/:tag` | session/API key, `assets:read` | One release; 404 when the tag is unknown |
| `POST /v1/device/:imei/assets/install` | session/API key, `devices.write`, strict HMAC | `{tag, asset, verifySha}` → resolves the asset and dispatches `ASSET_INSTALL` |
| `POST /v1/device/:imei/assets` | device keypair (`requireHMAC`) | The device's full installed snapshot; stored as a replace |
| `GET /v1/device/:imei/assets` | session/API key, `assets:read`, org-scoped | The stored snapshot for one device |
| `GET /v1/assets/adoption` | session/API key, `assets:read`, org-scoped | Per kind+digest, how many devices in the estate have it and how many are behind |

The release GETs are session/API-key authenticated with the `assets:read` scope (a new
fixed role, `assets:reader`, in the catalog). The data is public, but the console is the
only intended client and the scope keeps an API key from reading more than it was
granted. The per-device read uses the same scope; the install uses `devices.write`.

## Classification

`internal/application/assets.Classify` maps a file name to `(kind, arch)`:

| kind | match |
|:--|:--|
| `apk` | `*.apk` |
| `cli` | `vyzorix-cli-*` |
| `adb` | `adb-*` |
| `docker` | `docker-*` |
| `runsc` | `runsc-*` |
| `container-tier` | `debian-container-*` |
| `rootfs-core` | `debian-core-*` |
| `rootfs-extended` | `debian-extended-*` |
| `builder` | `layer3-*` |
| `template` | `vfd-*` (a working self-host example, not installed) |
| `manifest` | `version.json`, `SHA256SUMS`, `BUILD-*.md` |
| `other` | anything else |

Architecture is normalised from the name (`arm64`/`aarch64` → `arm64`,
`x86_64`/`amd64` → `x86_64`, `armeabi-v7a`/`armhf` → `armeabi-v7a`). An unknown name is
`other`; the page never hides an asset because a naming convention changed.

The **GitHub asset `digest`** is authoritative, and the install handler cross-checks it
against the release's `SHA256SUMS` when that file is present: a disagreement refuses the
install with the reason, so a broken release is never installed. `SHA256SUMS` is the publisher's own
cross-check; a mismatch is a broken release, and the device refuses the bytes.

## Storage

`device_assets` (migration group `assets`, step `create_device_assets_table`):

| column | meaning |
|:--|:--|
| `device_id` | the device |
| `kind` | classifier kind |
| `name` | the asset file name |
| `version` | the release tag it came from |
| `sha256` | the digest the device verified (empty when the build has no digest, e.g. a bundled CLI) |
| `arch` | normalised architecture |
| `state` | `installed` (the device only reports healthy installs) |
| `installed_at` | device clock, ms |
| `reported_at` | server clock, ms |

Primary key `(device_id, kind)`: the latest verified install for a kind wins. The index
`(kind, sha256)` is what a future "N devices behind" aggregation will use.

The write is a **replace**: the device sends its whole marker set, rows it no longer
reports are deleted, so a removed asset does not linger as installed.

`AdoptionByOrganization` groups that table by `(kind, sha256)` for the organization and
counts the total per kind, so the page can say "N installed · M behind" and the header
can sum the estate's lag. The query ignores deregistered devices.

## Device flow

1. `ASSET_INSTALL` arrives on the socket (or the HTTP fallback).
2. `AssetInstallCommand` parses it and asks `AssetInstallRunner` to start.
3. The runner checks its own state first: same kind + same digest + healthy → `SKIPPED`
   ("already installed"), no bytes move.
4. Otherwise it downloads with the OTA client (Range resume, whole-percent progress,
   checksum), verifies, and calls the per-kind applier:
   - `apk` → the system installer;
   - `cli`, `builder`, `adb` → the overlay's `usr-local` (survives a rootfs swap);
   - `container-tier`, `rootfs-core`, `rootfs-extended`, `docker`, `runsc` → the rootfs.
5. `AssetInstallNotification` (id 4, channel `vyzorix-assets`) shows the stage:
   downloading (determinate bar), verifying, extracting, installed — or the failure
   reason with **Resume**. A running download offers **Pause**; the staged bytes are kept.
6. `AssetStateReporter` posts the full snapshot on every connection and after each
   install, device-signed. The command also carries `target` (`container` or `app`), so the
   device does not have to infer placement from the kind. The applier writes `files/asset-<kind>.installed` (sha, version,
   name); the reporter reads those plus the boot installers' markers.

## Client

`apps/VyzoriX_web/src/ui/pages/updates/assets/`:

- `assets-releases.tsx` — the page: a searchable Combobox device picker, summary tiles,
  per-kind installed versions, kind/arch/channel filters, estate adoption per card,
  release sections and asset cards. Status per card is `Installed` (digest matches),
  `Installed: <version>` (same kind, different digest), `Not installed`, or
  `Installing…` (optimistic, polled until the device reports).
- The changelog opens a **Drawer** with the release notes (a small markdown renderer)
  and a delta block: what the device has now, what the release carries, and whether the
  digest changes.
- `Push to device` opens a **Modal** sheet with the target (`container`/`app`), the full
  checksum, the device picker, and a warning when the asset's architecture is not in the
  device's reported ABIs.
- First load shows skeleton cards; the toolbar shows the last successful read time and
  the unreachable banner keeps that list.
- Every action is rendered from the server's capability flags: `Push to device` is wrapped
  in `PermissionAction action="devices.write" scope="devices:*"` and the nav entry requires
  `assets.read`, so a member without the grant never sees the button. Errors use
  `ApiErrorSurface`, an empty result uses `EmptySurface` (with a clear-filters action), and
  soft states use `StatusSurface` — the same primitives the device pages use.
- `doc-links.ts` — the public documentation slugs used by the hints.
- `src/hooks/assets/index.ts` — the data layer (`useReleaseAssets`,
  `useDeviceAssets`, `useInstallAsset`). The UI layer may not import the API client, so
  every call lives here.
- `src/ui/components/shared/doc-hint.tsx` — the console-style help callout.

The page is read + push only: no upload form, no per-device matrix, no scheduling.

## Documentation hints

Each kind has a hint that links to the public docs. The slugs mirror the public
`docs/*.md` files in the `Vyzorix/vyzorix` umbrella repo:

| kind | public page |
|:--|:--|
| `docker`, `runsc`, `rootfs-*` | `/documentation/container/` |
| `apk` | `/documentation/android/` |
| `adb` | `/documentation/android-usage/` |
| `cli` | `/documentation/device-cli/` |
| `builder` | `/documentation/builder/` |
| `template` | `/documentation/deploy/` |
| `manifest` | `/documentation/manifest/` |
| updates | `/documentation/updates/` |
| the page itself | `/documentation/assets/` |

If a public page is renamed, update `tools/build-docs.mjs` in the umbrella repo and
`doc-links.ts` together so a hint never 404s.

## Storage footprint

Android attributes the container's bytes to the agent's **app data**, so a device with
the full runtime shows a large app size. Approximate extracted sizes (the compressed
download is smaller):

| Piece | Extracted | Notes |
|:--|--:|:--|
| `container-tier` | ~900 MB+ | the full runtime: userspace + engines |
| `rootfs-core` | ~145 MB | the Debian userspace |
| `rootfs-extended` | ~108 MB | optional tooling (git, python3, tmux) |
| `docker` | ~150 MB | engine, CLI and podman |
| `runsc` | ~48 MB | gVisor runtime and sidecars |
| `cli` / `builder` | ~10 MB | overlay, survives a rootfs swap |
| **Docker tier total** | **900 MB+** | rootfs + extended + docker + runsc, before any images |

The Assets page shows the compressed size on the card and an "unpacked" note for the
large kinds, plus a persistent warning that Docker can take 900 MB or more and that
Android reports it as the app's data. The public docs carry the same note in
`container.md`, `assets.md`, `android.md` (Requirements) and `android-usage.md`.

## Verification (2026-12-06)

Against the local API and the API 28 x86_64 emulator:

- The device reported 5 installed assets (cli, adb, runsc, rootfs-core, builder);
  `GET /v1/device/:imei/assets` returned them with digests.
- Pushing `adb-x86_64` produced the download bar, extraction, a marker and an
  executable `adb`; a repeat was `SKIPPED`; a bad URL produced `FAILED` with the reason
  and a **Resume** action.
- Pushing `runsc-x86_64` through `POST /v1/device/:imei/assets/install` placed `runsc`
  in the rootfs.
- `GET /v1/assets` returned 22 releases with classified assets and digests.

## Operational notes

- The release repo is public. `GITHUB_RELEASE_TOKEN` only raises the anonymous GitHub
  rate limit (60 → 5 000/hour); the 60s cache absorbs a page refresh.
- `GITHUB_RELEASE_REPO` accepts `owner/repo` (default `VinnsEdesigner/gz-_ASSETS`) or a
  bare repo name.
- Publishing a release must keep `make_latest: false` when it carries an APK, or
  `releases/latest/download/debian-core-*` breaks the rootfs fetch.

## Still open

- Estate-wide "N devices behind" aggregation (the per-device read exists; an org-scoped
  group-by endpoint does not).
- Bulk push and a push sheet with arch-mismatch warnings.
