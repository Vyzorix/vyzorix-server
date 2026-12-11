# Art

A semantic illustration registry backed by GitHub's **Octovisuals**
(`@primer/octovisuals-react`). Pages ask for a **topic**; this folder maps it to an
Octovisuals component and renders it inline so the two-tone art is theme-aware.

```tsx
import { TopicArt } from '@/lib/art';

<TopicArt topic="terminal-toolbar" size={200} />
```

## Why inline SVG, not `<img>`

Octovisuals are two-tone: primary strokes use `currentColor` (so they inherit the
theme's text colour) and accent shapes use one fixed colour. An `<img src>` cannot
inherit `currentColor`, so `TopicArt` renders the component inline and retints the
accent to the brand primary. That is what makes the art adapt to every theme.

## Rules

- **Never import an Octovisual in a page.** `TopicArt` is the only entry point.
- **One topic maps to one component.** Duplicates are allowed when two topics are
  genuinely the same concept (e.g. `credentials` and `terminal-security` both use
  the lock).
- **`animate`** plays the line-draw animation and respects `prefers-reduced-motion`.
- **Keep the alt text specific.** It is used when the art is not decorative.

## Topics

The topic list lives in `registry.ts` (`ART_TOPICS`). Every topic resolves to a ready
Octovisual; there is no pending state in normal operation.

## License

Octovisuals is published by GitHub as `UNLICENSED`. See `CREDITS.md` — clear the
license before distributing this app publicly with the package bundled.
