import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { OrganisationGate } from '@/ui/components/layout/organisation-gate';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';

const { server } = setupIntegrationTest();

function buildRouter(pathname = '/') {
  const rootRoute = createRootRoute({
    component: () => (
      <OrganisationGate>
        <Outlet />
      </OrganisationGate>
    ),
  });
  const page = (path: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>console content</div> });
  const routeTree = rootRoute.addChildren([
    page('/'),
    createRoute({ getParentRoute: () => rootRoute, path: '/app', component: () => <div>home onboarding</div> }),
    page('/app/devices'),
  ]);

  return createRouter({ routeTree, history: createMemoryHistory({ initialEntries: [pathname] }) });
}

function renderGate(pathname = '/') {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={buildRouter(pathname)} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function seedOrganizations(organizations: unknown[]) {
  server.use(http.get('/v1/organizations', () => HttpResponse.json({ organizations })));
}

describe('OrganisationGate', () => {
  it('renders the home so it can host the create-organisation onboarding', async () => {
    seedOrganizations([]);
    renderGate('/app');

    expect(await screen.findByText('home onboarding')).toBeInTheDocument();
  });

  it('sends an organisation route back to the home when there is no organisation', async () => {
    seedOrganizations([]);
    renderGate('/app/devices');

    expect(await screen.findByText('home onboarding')).toBeInTheDocument();
    expect(screen.queryByText('console content')).not.toBeInTheDocument();
  });

  it('sends a stale selected organisation back to the home', async () => {
    useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-2' } as never);
    seedOrganizations([{ id: 'org-1', name: 'Acme', role: 'super_admin' }]);
    renderGate('/app/devices');

    expect(await screen.findByText('home onboarding')).toBeInTheDocument();
    expect(screen.queryByText('console content')).not.toBeInTheDocument();
  });

  it('renders the routed console when the account has an organisation', async () => {
    useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
    seedOrganizations([{ id: 'org-1', name: 'Acme', role: 'super_admin' }]);
    renderGate();

    expect(await screen.findByText('console content')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Create organisation' })).not.toBeInTheDocument();
  });
});
