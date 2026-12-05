# VyzoriX web console

The React console for Vyzorix. It talks to the server's REST and GraphQL APIs and is
served at `/app`.

## Run

```bash
cd apps/VyzoriX_web
npm install
npm run dev        # vite dev server
npm run build      # production build
npm run preview    # preview the build
```

## Check

```bash
npm run lint
npm run typecheck
npm test
```

## Structure

```text
src/
  ui/            pages and components, by feature
  routes/        TanStack Router routes (/app/*)
  hooks/         data hooks (generated react-query + app hooks)
  domain/        wire and view types
  lib/           transport, stores, helpers
  test/          unit and component tests
```

## Documentation

Current server documentation is in [`../../DOCUMENTATION/`](../../DOCUMENTATION/README.md).
