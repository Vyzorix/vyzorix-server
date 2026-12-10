import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { AppsEmpty, type AppsEmptyProps } from '@/ui/pages/apps/apps-empty';

function renderEmpty(props: AppsEmptyProps) {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const home = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <AppsEmpty {...props} />,
  });
  const provisioning = createRoute({
    getParentRoute: () => rootRoute,
    path: '/app/admin/provisioning',
    validateSearch: (search: Record<string, unknown>) => ({
      tab: typeof search.tab === 'string' ? search.tab : undefined,
    }),
    component: () => <div>provisioning</div>,
  });

  render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <RouterProvider
        router={createRouter({
          routeTree: rootRoute.addChildren([home, provisioning]),
          history: createMemoryHistory({ initialEntries: ['/'] }),
        })}
      />
    </ThemeContext.Provider>,
  );
}

const NONE: AppsEmptyProps = {
  canRead: true,
  canWrite: false,
  canProvision: false,
  canReadProvisioning: false,
};

describe('AppsEmpty', () => {
  it('walks a member who can provision through the four steps', async () => {
    renderEmpty({ ...NONE, canProvision: true });

    expect(await screen.findByText('This device has no applications yet')).toBeInTheDocument();
    expect(screen.getByText('Connect the git repository')).toBeInTheDocument();
    expect(screen.getByText('Point a source at the manifests')).toBeInTheDocument();
    expect(screen.getByText('Sync the source')).toBeInTheDocument();
    expect(screen.getByText('Watch the app land here')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Open provisioning/ })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Read the provisioning guide/ })).toHaveAttribute(
      'href',
      'https://vyzorix.github.io/documentation/provisioning/',
    );
    expect(document.querySelector('[data-art-topic="provisioning"]')).toBeInTheDocument();
  });

  it('points a provisioning reader at the guide without the steps', async () => {
    renderEmpty({ ...NONE, canReadProvisioning: true });

    expect(await screen.findByText('Nothing is deployed into this container yet')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /See how provisioning works/ })).toBeInTheDocument();
    expect(screen.queryByText('Connect the git repository')).not.toBeInTheDocument();
  });

  it('tells a hosted-apps writer that installing is provisioning work', async () => {
    renderEmpty({ ...NONE, canWrite: true });

    expect(await screen.findByText('Nothing is deployed into this container yet')).toBeInTheDocument();
    expect(screen.getByText(/installing one is provisioning work/i)).toBeInTheDocument();
    expect(screen.queryByText('Connect the git repository')).not.toBeInTheDocument();
  });

  it('states the container is empty for a read-only member', async () => {
    renderEmpty(NONE);

    expect(
      await screen.findByText('This device has no applications deployed into the container yet'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /What runs in the container/ })).toHaveAttribute(
      'href',
      'https://vyzorix.github.io/documentation/container/',
    );
    expect(document.querySelector('[data-art-topic="resources"]')).toBeInTheDocument();
  });

  it('refuses without hosted apps access', async () => {
    renderEmpty({ canRead: false, canWrite: false, canProvision: true, canReadProvisioning: true });

    expect(await screen.findByText('No access to hosted apps')).toBeInTheDocument();
    expect(document.querySelector('[data-art-topic="error-access"]')).toBeInTheDocument();
  });
});
