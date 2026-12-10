import { describe, it, expect, beforeEach } from 'vitest';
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
import { OrgOverviewPage } from '@/ui/pages/home/org-overview-page';
import { useAuthStore } from '@/stores';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

const ORG_GRANTS = [
  'devices.read:devices:*',
  'devices.write:inbox:*',
  'devices.telemetry.read:telemetry:*',
  'alerts.read:org:*',
  'assets.read:assets:*',
  'audit.read:org:*',
];

function stubCapabilities(
  grants: string[] = ORG_GRANTS,
  flags: { hasOrganization?: boolean; hasDevices?: boolean } = {},
) {
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: grants,
        instance_role: 'none',
        has_organization: flags.hasOrganization ?? true,
        has_devices: flags.hasDevices ?? true,
      }),
    ),
  );
}

function stubEstate(total: number, online: number, appVersion = '0.2.9') {
  server.use(
    http.get('/v1/dashboard/stats', () =>
      HttpResponse.json({
        total_devices: total,
        online_devices: online,
        offline_devices: total - online,
        pending_devices: 0,
      }),
    ),
    http.get('/v1/devices', () =>
      HttpResponse.json({
        devices:
          total === 0
            ? []
            : [
                {
                  imei: 'imei-1',
                  device_name: 'old-pixel-4',
                  model: 'Pixel 4',
                  manufacturer: 'Google',
                  online: online > 0,
                  last_seen: Date.now() - 60_000,
                  app_version: appVersion,
                },
              ],
        total,
      }),
    ),
  );
}

function renderHome() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const home = createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => <OrgOverviewPage /> });
  const stub = (path: string) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <div>{path}</div> });
  const tree = rootRoute.addChildren([
    home,
    stub('/app/devices'),
    stub('/app/telemetry'),
    stub('/app/alerts'),
    stub('/app/updates'),
    stub('/app/logs'),
    stub('/app/terminal'),
  ]);

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <RouterProvider router={createRouter({ routeTree: tree, history: createMemoryHistory({ initialEntries: ['/'] }) })} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({
    user: { id: 'user-1', name: 'Ada Lovelace', email: 'ada@vyzorix.test' },
    organizationId: 'org-1',
    isAuthenticated: true,
  } as never);
  stubCapabilities();
  server.use(
    http.get('/v1/alerts/summary', () =>
      HttpResponse.json({ firing: 0, pending: 0, rules_enabled: 2, rules_disabled: 0 }),
    ),
    http.get('/v1/alerts/instances', () => HttpResponse.json({ instances: [], total: 0 })),
    http.get('/v1/device/inbox', () => HttpResponse.json({ requests: [], pagination: { total: 0 } })),
    http.get('/v1/updates/status', () =>
      HttpResponse.json({ sync: { status: 'idle' }, latest: { version: '1.2.3', apkSize: 1024, releaseType: 'minor' } }),
    ),
    http.get('/v1/logs', () => HttpResponse.json({ entries: [], page: { has_more: false } })),
  );
});

describe('OrgOverviewPage', () => {
  it('greets the person and summarises the estate', async () => {
    stubEstate(3, 2);
    renderHome();

    expect(await screen.findByRole('heading', { name: /good (morning|afternoon|evening), ada/i })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText('2/3')).toBeInTheDocument());
    expect(screen.getByText('Devices online')).toBeInTheDocument();
    expect(screen.getByText('Firing alerts')).toBeInTheDocument();
  });

  it('lists the devices that need attention', async () => {
    stubEstate(3, 2);
    renderHome();

    await waitFor(() => expect(screen.getByText('old-pixel-4')).toBeInTheDocument());
    expect(screen.getByRole('tab', { name: /offline/i })).toBeInTheDocument();
  });

  it('opens with the first-run guide when the estate is empty', async () => {
    server.use(
      http.get('/v1/alerts/summary', () =>
        HttpResponse.json({ firing: 0, pending: 0, rules_enabled: 0, rules_disabled: 0 }),
      ),
    );
    stubEstate(0, 0);
    renderHome();

    expect(await screen.findByRole('heading', { name: 'Start with one phone.' })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText('Start with one phone.')).toBeInTheDocument());
    expect(screen.getByText((_, element) => element?.textContent === '0 of 3 done')).toBeInTheDocument();
    expect(screen.getAllByText(/no phones yet/i).length).toBeGreaterThan(0);
  });

  it('asks a member with no organisation to create one', async () => {
    stubCapabilities([], { hasOrganization: false, hasDevices: false });
    stubEstate(0, 0);
    renderHome();

    expect(
      await screen.findByText('Create your organisation to open the console'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Create your organisation/ })).toBeInTheDocument();
    expect(screen.queryByText('Devices online')).not.toBeInTheDocument();
  });

  it('walks an organisation with no device through enrolling one', async () => {
    stubCapabilities(ORG_GRANTS, { hasOrganization: true, hasDevices: false });
    stubEstate(0, 0);
    renderHome();

    expect(
      await screen.findByText('Your organisation is ready — enrol the first phone'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Open the install guide/ })).toBeInTheDocument();
    expect(screen.getByText('Enter the pairing code')).toBeInTheDocument();
  });

  it('banners a new agent release when devices are behind and the member can push it', async () => {
    stubCapabilities([...ORG_GRANTS, 'updates.write:updates:*']);
    stubEstate(3, 2);
    renderHome();

    expect(await screen.findByText(/on an older agent build/)).toBeInTheDocument();
    expect(screen.getByText('1.2.3')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /Dismiss the update notice/ }));
    expect(screen.queryByText(/on an older agent build/)).not.toBeInTheDocument();
  });

  it('stays quiet when every device already runs the latest build', async () => {
    stubCapabilities([...ORG_GRANTS, 'updates.write:updates:*']);
    stubEstate(3, 2, '1.2.3');
    renderHome();

    await waitFor(() => expect(screen.getByText('old-pixel-4')).toBeInTheDocument());
    expect(screen.queryByText(/on an older agent build/)).not.toBeInTheDocument();
  });

  it('stays quiet for a member who cannot push updates', async () => {
    stubEstate(3, 2);
    renderHome();

    await waitFor(() => expect(screen.getByText('old-pixel-4')).toBeInTheDocument());
    expect(screen.queryByText(/on an older agent build/)).not.toBeInTheDocument();
  });

  it('hides the signals panel without alert or asset access', async () => {
    stubCapabilities(['devices.read:devices:*']);
    stubEstate(1, 1);
    renderHome();

    await waitFor(() => expect(screen.getByText('old-pixel-4')).toBeInTheDocument());
    expect(screen.queryByRole('heading', { name: 'Signals' })).not.toBeInTheDocument();
    expect(screen.queryByText('Firing alerts')).not.toBeInTheDocument();
  });
});
