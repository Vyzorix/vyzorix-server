import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { OrganisationGate } from '@/ui/components/layout/organisation-gate';

const { server } = setupIntegrationTest();

function renderGate(pathname: string, queryClient: QueryClient = createTestQueryClient()) {
  const rootRoute = createRootRoute({
    component: () => (
      <OrganisationGate>
        <div>console content</div>
      </OrganisationGate>
    ),
  });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: [pathname] }),
  });

  render(
    <QueryClientProvider client={queryClient}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );

  return queryClient;
}

function seedOrganizations(organizations: unknown[]) {
  server.use(http.get(/\/organizations$/, () => HttpResponse.json({ organizations })));
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: 'org-1',
    mfaPolicyBlockedOrg: null,
    user: {
      id: 'u1',
      name: 'User One',
      email: 'u1@example.test',
      needs_organization: false,
      organizations: [{ id: 'org-1', name: 'Acme', role: 'super_admin' }],
    },
  } as never);
});

describe('OrganisationGate instance axis', () => {
  it('lets the instance admin route through while the organisation requires MFA', async () => {
    server.use(
      http.get(/\/organizations$/, () =>
        HttpResponse.json({ organizations: [{ id: 'org-1', name: 'Acme', role: 'super_admin' }] }),
      ),
      http.get('/v1/auth/mfa/status', () =>
        HttpResponse.json({ mfa_enabled: false, required_by_org: true }),
      ),
    );

    renderGate('/app/admin/instance-admins');

    expect(await screen.findByText('console content')).toBeInTheDocument();
    expect(screen.queryByText('Two-factor authentication required')).not.toBeInTheDocument();
  });

  it('lets the instance admin route through with no organisation at all', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: null,
      mfaPolicyBlockedOrg: null,
    } as never);
    seedOrganizations([]);

    renderGate('/app/admin/instance-admins');

    expect(await screen.findByText('console content')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Create organisation' })).not.toBeInTheDocument();
  });

  it('lets account surfaces through with no organisation', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: null,
      mfaPolicyBlockedOrg: null,
    } as never);
    seedOrganizations([]);

    renderGate('/app/profile');

    expect(await screen.findByText('console content')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Create organisation' })).not.toBeInTheDocument();
  });

  it('still shows the create surface for organisation content when there is no organisation', async () => {
    useAuthStore.setState({
      isAuthenticated: true,
      organizationId: null,
      mfaPolicyBlockedOrg: null,
    } as never);
    seedOrganizations([]);

    renderGate('/app/devices');

    expect(await screen.findByRole('heading', { name: 'Create organisation' })).toBeInTheDocument();
  });

});
