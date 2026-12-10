import { createRouter } from '@tanstack/react-router';
import { EmptyState } from '@vyzorix/ui';
import { routeTree } from './routeTree.gen';
import { Page } from './ui/components/layout';

function NotFound() {
  return (
    <Page title="Not found" subTitle="That page does not exist">
      <EmptyState message="The page you were looking for is not here." icon="alert-triangle" />
    </Page>
  );
}

function Pending() {
  return (
    <div
      role="status"
      aria-live="polite"
      style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', minHeight: '60vh' }}
    >
      <style>{'@keyframes vyz-route-spin{to{transform:rotate(360deg)}}'}</style>
      <span
        aria-hidden
        style={{
          width: 26,
          height: 26,
          display: 'inline-block',
          borderRadius: '50%',
          border: '2px solid rgba(140,140,140,.35)',
          borderTopColor: '#b3b3b3',
          animation: 'vyz-route-spin .8s linear infinite',
        }}
      />
      <span style={{ position: 'absolute', width: 1, height: 1, overflow: 'hidden', clip: 'rect(0 0 0 0)' }}>
        Loading
      </span>
    </div>
  );
}

export function getRouter() {
  return createRouter({
    routeTree,
    defaultPreload: 'intent',
    defaultNotFoundComponent: NotFound,
    defaultPendingComponent: Pending,
    defaultPendingMs: 120,
    defaultPendingMinMs: 250,
  });
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>;
  }
}
