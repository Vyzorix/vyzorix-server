# Vyzorix marketing site

The static landing page published at <https://vyzorix.github.io/>. The source lives
here; `../pages/` is the build output.

## Structure

| Path | What it is |
|:--|:--|
| `src/index.html` | The page shell, with `<!-- include:partials/... -->` directives. |
| `src/partials/` | Head, icons, header, footer, and one file per section. |
| `src/styles/` | Tokens and base, chrome, sections, motion, and the dark theme. |
| `src/scripts/` | Header, scroll reveal, terminal typing, FAQ, year, theme, init. |
| `assets/` | Brand images (favicon, social card, wordmark, mark). |

## Build

```bash
npm run marketing:build
# or: node marketing/marketing-site/build.mjs
```

The build concatenates the styles and scripts, resolves the includes, and writes
`../pages/index.html`, `../pages/assets/css/site.css` and `../pages/assets/js/site.js`.

## Preview

```bash
npm run marketing:serve
# http://localhost:8080
```

## Publish

Copy `index.html` and `assets/` from `../pages/` into the `vyzorix.github.io`
repository. Leave its `documentation/`, `robots.txt`, `sitemap.xml` and `.nojekyll` in
place.
