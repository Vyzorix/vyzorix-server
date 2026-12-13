import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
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
import { http, HttpResponse } from 'msw';
import { DeviceGate } from '@/ui/components/layout/device-gate';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';

const { server } = setupIntegrationTest();

function stubCapabilities(hasDevices: boolean) {
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: [],
        instance_role: 'none',
        has_organization: true,
        has_devices: hasDevices,
      }),
    ),
  );
}

function renderGate(pathname: string) {
  const rootRoute = createRootRoute({
    component: () => (
      <DeviceGate>
        <Outlet />
      </DeviceGate>
    ),
  });
  const page = (path: string, text: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>{text}</div> });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      page('/app', 'home onboarding'),
      page('/app/telemetry', 'telemetry content'),
      page('/app/terminal', 'terminal content'),
    ]),
    history: createMemoryHistory({ initialEntries: [pathname] }),
  });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={router} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('DeviceGate', () => {
  it('sends a device route home when the account has no device', async () => {
    useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
    stubCapabilities(false);
    renderGate('/app/telemetry');

    expect(await screen.findByText('home onboarding')).toBeInTheDocument();
    expect(screen.queryByText('telemetry content')).not.toBeInTheDocument();
  });

  it('renders a device route when the account has a device', async () => {
    useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
    stubCapabilities(true);
    renderGate('/app/terminal');

    expect(await screen.findByText('terminal content')).toBeInTheDocument();
  });

  it('leaves a non-device route alone', async () => {
    useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
    stubCapabilities(false);
    renderGate('/app');

    expect(await screen.findByText('home onboarding')).toBeInTheDocument();
  });
});
