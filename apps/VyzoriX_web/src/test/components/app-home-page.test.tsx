import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { AppHomePage } from '@/ui/pages/home/app-home-page';
import { useAuthStore } from '@/stores';
import { useThemeStore } from '@/stores/theme-store';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function stubCapabilities(hasOrganization: boolean) {
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: [],
        instance_role: 'none',
        has_organization: hasOrganization,
        has_devices: hasOrganization,
      }),
    ),
  );
}

function stubOrganizations(organizations: Array<{ id: string; name: string; role: string }>) {
  server.use(http.get('/v1/organizations', () => HttpResponse.json({ organizations })));
}

function renderHome() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const stub = (path: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>{path}</div> });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({ getParentRoute: () => rootRoute, path: '/app', component: () => <AppHomePage /> }),
      stub('/app/overview'),
      stub('/app/organizations/new'),
    ]),
    history: createMemoryHistory({ initialEntries: ['/app'] }),
  });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );

  return router;
}

beforeEach(() => {
  useThemeStore.getState().setFollowSystem(false);
  useThemeStore.getState().setTheme('dark');
  useAuthStore.setState({
    user: { id: 'user-1', name: 'Ada Lovelace', email: 'ada@vyzorix.test' },
    organizationId: null,
    isAuthenticated: true,
  } as never);
});

describe('AppHomePage', () => {
  it('lists the organisations with the member role', async () => {
    stubCapabilities(true);
    stubOrganizations([
      { id: 'org-1', name: 'Acme', role: 'admin' },
      { id: 'org-2', name: 'Beta', role: 'viewer' },
    ]);
    renderHome();

    expect(await screen.findByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('Beta')).toBeInTheDocument();
    expect(screen.getByText('Admin')).toBeInTheDocument();
    expect(screen.getByText('Viewer')).toBeInTheDocument();
  });

  it('selects the organisation and opens the overview', async () => {
    stubCapabilities(true);
    stubOrganizations([{ id: 'org-1', name: 'Acme', role: 'admin' }]);
    let selected = '';
    server.use(
      http.post('/v1/auth/organizations/select', async ({ request }) => {
        const body = (await request.json()) as { organization_id?: string };
        selected = body.organization_id ?? '';
        return HttpResponse.json({ organization_id: selected, organization_name: 'Acme', role: 'admin' });
      }),
    );

    const router = renderHome();
    await userEvent.click(await screen.findByRole('button', { name: /Acme/ }));

    await waitFor(() => expect(selected).toBe('org-1'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/app/overview'));
  });

  it('offers the app theme and language on the home', async () => {
    stubCapabilities(true);
    stubOrganizations([{ id: 'org-1', name: 'Acme', role: 'admin' }]);
    renderHome();

    // The home re-renders when the organisation list arrives; wait for that first so
    // the controls are the ones the user ends up with, not a first-pass copy.
    await screen.findByText('Acme');
    expect(await screen.findByText('Appearance and language')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Light' }));
    expect(useThemeStore.getState().themeId).toBe('light');
    expect(useThemeStore.getState().followSystem).toBe(false);

    await userEvent.click(screen.getByRole('button', { name: 'System' }));
    expect(useThemeStore.getState().followSystem).toBe(true);

    expect(await screen.findByLabelText('Interface language')).toBeInTheDocument();
  });

  it('offers organisation creation to an account with none', async () => {
    stubCapabilities(false);
    stubOrganizations([]);
    renderHome();

    await waitFor(() =>
      expect(screen.getByRole('button', { name: /Create your organisation/ })).toBeInTheDocument(),
    );
  });
});
