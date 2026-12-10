import { describe, expect, it } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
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
import { SystemPage } from '@/ui/pages/admin-system/system-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function capabilities(instanceRole: string) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({
      personal: [],
      instance: [],
      org: [],
      instance_role: instanceRole,
      has_organization: true,
      has_devices: true,
    }),
  );
}

function admins() {
  return http.get(/instance\/admins$/, () =>
    HttpResponse.json({
      users: [
        { id: 'u1', email: 'admin@example.test', name: 'Ada', instance_role: 'instance_admin', disabled: false },
        { id: 'u2', email: 'viewer@example.test', name: 'Grace', instance_role: 'instance_viewer', disabled: false },
      ],
    }),
  );
}

function systemInfo() {
  return http.get(/instance\/system$/, () =>
    HttpResponse.json({
      generated_at: '2026-12-10T15:00:00Z',
      version: 'v0.3.1',
      go_version: 'go1.27.4',
      hostname: 'vyzorix-host',
      uptime_seconds: 5400,
      goroutines: 12,
      go_num_cpu: 4,
      database: 'sqlite',
      schema_version: 152,
      device_count: 5,
      org_count: 2,
      user_count: 4,
    }),
  );
}

function buildRouter() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const make = (path: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>{path} page</div> });
  return createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({ getParentRoute: () => rootRoute, path: '/app/admin/system', component: SystemPage }),
      make('/app/updates'),
      make('/app/admin/instance-admins'),
    ]),
    history: createMemoryHistory({ initialEntries: ['/app/admin/system'] }),
  });
}

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={buildRouter()} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('SystemPage', () => {
  it('refuses the page to a caller without instance authority', async () => {
    server.use(capabilities('none'));
    renderPage();
    await waitFor(() => expect(screen.getByText(/instance authority required/i)).toBeInTheDocument());
    expect(screen.queryByText('Console', { selector: 'div' })).not.toBeInTheDocument();
  });

  it('shows the console build and the instance admins', async () => {
    server.use(capabilities('instance_admin'), admins(), systemInfo());
    renderPage();

    expect(await screen.findByTestId('app-version')).toHaveTextContent(/^console (dev|v\d)/i);
    const card = (await screen.findByText('Instance admins')).closest('section');
    expect(card).not.toBeNull();
    expect(within(card as HTMLElement).getByText('Active admins')).toBeInTheDocument();
    await waitFor(() => expect(within(card as HTMLElement).getAllByText('2').length).toBeGreaterThan(0));
    expect(within(card as HTMLElement).getByRole('link', { name: /manage instance admins/i })).toHaveAttribute(
      'href',
      '/app/admin/instance-admins',
    );
  });

  it('reports the API build and runtime from the instance endpoint', async () => {
    server.use(capabilities('instance_admin'), admins(), systemInfo());
    renderPage();

    expect(await screen.findByText('v0.3.1')).toBeInTheDocument();
    expect(screen.getByText('1h 30m')).toBeInTheDocument();
    expect(screen.getByText('go1.27.4')).toBeInTheDocument();
    expect(screen.getByText('sqlite')).toBeInTheDocument();
    expect(screen.getByText('152')).toBeInTheDocument();
  });

  it('links to the support bundle download', async () => {
    server.use(capabilities('instance_admin'), admins(), systemInfo());
    renderPage();
    expect(await screen.findByRole('link', { name: /download support bundle/i })).toHaveAttribute(
      'href',
      '/v1/instance/support-bundle',
    );
  });
});
