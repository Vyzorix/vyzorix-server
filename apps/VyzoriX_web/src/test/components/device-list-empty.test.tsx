import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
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
import { DeviceListEmpty } from '@/ui/pages/devices/device-list/device-list-empty';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function stubCapabilities(grants: string[]) {
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({ personal: [], instance: [], org: grants, instance_role: 'none' }),
    ),
  );
}

function renderEmpty(props: { filtered?: boolean; onClearFilters?: () => void } = {}) {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const stub = (path: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>{path}</div> });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <RouterProvider
          router={createRouter({
            routeTree: rootRoute.addChildren([
              createRoute({
                getParentRoute: () => rootRoute,
                path: '/',
                component: () => (
                  <DeviceListEmpty filtered={props.filtered ?? false} onClearFilters={props.onClearFilters ?? (() => {})} />
                ),
              }),
              stub('/app/updates'),
            ]),
            history: createMemoryHistory({ initialEntries: ['/'] }),
          })}
        />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('DeviceListEmpty', () => {
  it('walks a member who can approve phones through enrolment', async () => {
    stubCapabilities(['devices.read:devices:*', 'devices.write:inbox:*']);
    renderEmpty();

    expect(await screen.findByText('No devices yet')).toBeInTheDocument();
    expect(await screen.findByText('Install the mini agent')).toBeInTheDocument();
    expect(screen.getByText('Start it from the notification')).toBeInTheDocument();
    expect(screen.getByText('Approve the phone')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Read the Android guide/ })).toHaveAttribute(
      'href',
      'https://vyzorix.github.io/documentation/android/',
    );
    expect(document.querySelector('[data-art-topic="provisioning"]')).toBeInTheDocument();
  });

  it('states an administrator approves phones for a member who cannot', async () => {
    stubCapabilities(['devices.read:devices:*']);
    renderEmpty();

    expect(await screen.findByText('No devices yet')).toBeInTheDocument();
    expect(screen.getByText(/An administrator approves each new phone/)).toBeInTheDocument();
    expect(screen.queryByText('Install the mini agent')).not.toBeInTheDocument();
  });

  it('keeps the filtered empty state about the filters', async () => {
    stubCapabilities(['devices.read:devices:*']);
    renderEmpty({ filtered: true });

    expect(await screen.findByText('No devices match these filters')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeInTheDocument();
    expect(document.querySelector('[data-art-topic="browse"]')).toBeInTheDocument();
  });
});
