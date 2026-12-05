# Release checklist

Use this for every tagged release. The goal is that a search result, a package page and a
release asset all agree on the same version and the same install command.

## 1. Before the tag

- [ ] Version bumped in the CLI, server and builder.
- [ ] `CHANGELOG.md` / release notes updated from the actual commits, not memory.
- [ ] Documentation updated for any new flag, endpoint or manifest field.
- [ ] CI green: server gate, client typecheck, tests, `pnpm i18n:check`.
- [ ] No secrets, `.env` files, local databases or build output staged.

## 2. Build the matrix

| Artifact | Platforms |
|:--|:--|
| `vyzorix` CLI | linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 |
| `vyzorix-builder` | linux/amd64, linux/arm64 |
| Server | linux/amd64, linux/arm64 (or the Docker image) |
| Android agent | signed APK (release keystore) |

- [ ] Reproducible builds where practical; record the toolchain versions.
- [ ] Generate `SHA256SUMS` and sign it.
- [ ] Verify the CLI runs on a clean machine: `vyzorix version`, `vyzorix login`.

## 3. Publish

- [ ] Create the tag (`vX.Y.Z`) on `main`.
- [ ] Open the GitHub release, paste the notes, attach the matrix and `SHA256SUMS`.
- [ ] Mark pre-1.0 releases as **pre-release**.
- [ ] Update the docs' install snippet and the landing page's download links.

## 4. After publishing

- [ ] Install from the published asset in a clean environment.
- [ ] Run the deploy pipeline end to end against a test device.
- [ ] Announce in the channels you actually use; link the release, not a screenshot.
- [ ] Note anything that broke in the next checklist so it is not rediscovered.

## 5. Console launch (January 2027)

- [ ] Point the custom domain at the Pages placeholder, then at the console.
- [ ] Swap `SITE_URL` in `apps/VyzoriX_web/src/routes/index.tsx` and the Pages meta tags.
- [ ] Verify `robots.txt`, `sitemap.xml`, canonical, OG image and JSON-LD on the live domain.
- [ ] Confirm `/` renders without a session and `/app/*` redirects to `/login`.
