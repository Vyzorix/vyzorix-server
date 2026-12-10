# Art

A semantic illustration registry. Pages ask for a **topic**; this folder decides
which file represents it and carries the license and source with it.

```tsx
import { TopicArt } from '@/lib/art';

<TopicArt topic="terminal-toolbar" size={200} />
```

## Rules

- **Never import an SVG in a page.** `TopicArt` is the only way to show art, so
  the license/source and the no-reuse rule are enforced in one place.
- **One topic per file.** The test fails if two topics point at the same asset.
  That is what stops the old "12 images for 30 pages" drift.
- **A missing file is fine.** The topic renders a branded placeholder and stays
  `pending`. A ready asset (file present) must have a real `license` and
  `source`; the test fails otherwise.
- **Keep the alt text specific.** It is used when the art is not decorative.

## Adding art

1. Download the SVG from the provider (see `CREDITS.md` for the policy).
2. Recolor it to the brand accent and optimize it (SVGO).
3. Save it as `assets/<topic>.svg`.
4. In `registry.ts`, set the topic's `license` and `source` (and `credit` when the
   license requires one).
5. Add a row to `CREDITS.md`.
6. Run `npx vitest run art-registry`.

## Topics

The topic list lives in `registry.ts` (`ART_TOPICS`). Add a topic there first,
then reserve its file in `DEFINITIONS`, then curate it. Current groups:

- Terminal: overview, getting started, CLI, toolbar, keys, recording, files, ADB,
  Docker, security.
- Empty/error: sessions, files, recordings, offline, access.
- Console: updates, provisioning, telemetry, commands, overview, members,
  credentials, MFA, providers, resources, scheduler, sources.
- Misc: service accounts, access, browse.

## Provider policy

- **illlustrations** (<https://github.com/realvjy/illlustrations>) — MIT. The
  primary set for technical and product scenes. Keep the vendored license at
  `assets/LICENSE-illlustrations.txt`.
- **CC0** (Open Peeps, Humaaans, Open Doodles) — public domain; no attribution.
  Use these for people and empty/error states when illlustrations has no fit.
- **unDraw** — custom license: free commercial use, no attribution, but it
  forbids redistributing the assets in packs. Use it only with a licensing
  review for a public repository, or when the files are not redistributed.
- **Tabler Illustrations are not usable here.** Tabler *Icons* are MIT, but Tabler
  *Illustrations* are a paid license that forbids use in a public open-source
  product. Do not add them.
