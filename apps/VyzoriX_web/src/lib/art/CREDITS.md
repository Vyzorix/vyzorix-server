# Illustration credits

The console illustrations are in-house: generated from Lucide geometry and
redrawn into the Vyzorix two-tone contract (96x96, stroke 4, `currentColor` +
one accent shape).

| Source | Package | License | Notes |
|---|---|---|---|
| Lucide | `lucide` (via `lucide-react`) | **ISC** | Geometry only, redrawn to our own two-tone SVG. ISC permits reuse provided the notice is retained. |

## Attribution

Lucide — <https://lucide.dev> — ISC License.
Copyright (c) Lucide Contributors.

The generated catalog (`catalog.ts`, ~266 illustrations) is produced by
`tooling/gen-illustrations.mjs`.

## Semantic mapping

`registry.ts` maps console topics to catalog names; `empty-art.ts` maps the
shared empty-state kinds (`sources`, `credentials`, `resources`, `activity`,
`providers`, `overview`, `serviceAccounts`, `scheduler`, `browse`, `access`,
`mfa`, `members`, notifications) to catalog names.
