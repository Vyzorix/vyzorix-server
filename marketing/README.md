# Vyzorix brand kit

Prepared pieces for the pre-launch window. Everything here is ready to copy into the GitHub
organisation and the Pages repository; nothing is published automatically.

**Live now:** the GitHub organisation [`Vyzorix`](https://github.com/Vyzorix), the hub at
[`Vyzorix/vyzorix`](https://github.com/Vyzorix/vyzorix) and the landing page at
<https://vyzorix.github.io/>. The production domain (`vyzorix.com`) is still a placeholder.

## 1. GitHub organisation and umbrella repo

Needs GitHub account access.

- [x] Claim the `Vyzorix` organisation.
- [x] Create `Vyzorix/vyzorix` and copy [`umbrella/README.md`](umbrella/README.md) as its README.
- [x] Move the repositories into the org: `vyzorix-server`, `vyzorix-cli`, `vyzorix-spec`,
      `vyzorix-builder`, `vyzorix-android`.
- [ ] Paste the [ecosystem section](umbrella/ECOSYSTEM.md) at the bottom of each repository's
      README so every repo links to the others.
- [x] Add repository topics: `android`, `android-server`, `device-estate`, `go`, `arm64`, `self-hosted`, `proot`.
- [ ] Pin the umbrella repo and the CLI in the organisation profile.

## 2. GitHub Pages placeholder

Needs GitHub account access.

The public documentation is **not** built from this repository's `DOCUMENTATION/`
folder. That folder is internal. The public docs live in `Vyzorix/vyzorix` under
`docs/`, are built with `npm run build` there, and are copied into the Pages repo as
`documentation/`. This repository's `marketing/pages/` supplies the landing page and
its assets.

- [x] Create `Vyzorix/vyzorix.github.io`.
- [x] Copy the contents of [`pages/`](pages/) to the repository root:
      `index.html`, `robots.txt`, `sitemap.xml` and `assets/`.
- [x] Enable Pages: **Settings → Pages → Deploy from a branch → `main` / root**.
- [x] Verify the page at `https://vyzorix.github.io/` (build `built`, HTTP 200).
- [ ] Check the social preview with <https://www.opengraph.xyz/>.
- [ ] When the console is live, add the custom domain (`CNAME`), keep this page as the marketing
      site, and redirect the old `github.io` URL.

The page already carries the title, description, canonical, Open Graph, Twitter Card and
`SoftwareApplication` JSON-LD.

## 3. Pre-launch content

- [ ] Publish [`articles/building-in-public.md`](articles/building-in-public.md) on Dev.to or
      Hashnode. The front matter includes `canonical_url`; set it to the final blog URL.
- [ ] Tag a release using [`releases/v0.1.0.md`](releases/v0.1.0.md) and
      [`releases/CHECKLIST.md`](releases/CHECKLIST.md). Replace the `<sha256>` placeholders with
      the real checksums.
- [ ] Link the article and the release from the umbrella README and the Pages page.

## 4. Web console (already in the codebase)

The console is split for launch:

| URL | What it is |
|:--|:--|
| `/` | Public, server-rendered landing page (`src/routes/index.tsx`) |
| `/login` | Sign-in page, `noindex` (`src/routes/login.tsx`) |
| `/app/*` | Authenticated console (`src/routes/app/*`) |

- [x] Landing page with product copy, architecture and CTAs.
- [x] Title, description, canonical, Open Graph, Twitter Card and JSON-LD in the route head.
- [x] `robots.txt` and `sitemap.xml` in `apps/VyzoriX_web/public/`.
- [x] 1200×630 social image at `apps/VyzoriX_web/public/brand/og-image.png`.
- [x] `/` renders without a session; `/app/*` redirects to `/login`; signed-in users on `/login`
      go to `/app/devices`.
- [ ] Replace `SITE_URL` in `src/routes/index.tsx` and the Pages meta tags when the domain is
      live.
- [ ] Re-run Lighthouse/SEO on the deployed domain and confirm the canonical URL.

## What not to do

- Do not index `/login` or `/app/*`; the landing page is the only public page for now.
- Do not publish the same article with different canonical URLs on two platforms.
- Do not tag a release before the checksums and install commands are verified on a clean machine.
