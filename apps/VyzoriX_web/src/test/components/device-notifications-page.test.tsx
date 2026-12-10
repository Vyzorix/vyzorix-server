import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { DeviceNotificationsPage } from '@/ui/pages/notifications/device-notifications-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function buildRouter() {
  const rootRoute = createRootRoute({ component: () => <Outlet /> });
  const make = (path: string, el: React.ReactNode) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <>{el}</> });
  const routeTree = rootRoute.addChildren([
    make('/', <DeviceNotificationsPage />),
    make('/app/devices/$imei', <div>device page</div>),
  ]);
  return createRouter({ routeTree, history: createMemoryHistory({ initialEntries: ['/'] }) });
}

function renderPage() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RouterProvider router={buildRouter()} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

const DEVICES = {
  entries: [
    {
      id: 'n1',
      eventType: 'registration_request',
      channel: 'in_app',
      deviceId: 'dev-1',
      sentAt: 1767312000000,
      success: true,
      payload: JSON.stringify({
        deviceId: 'dev-1',
        deviceName: 'Pixel 8',
        model: 'Pixel 8',
        manufacturer: 'Google',
        expiresAt: 1767312600000,
      }),
      errorMsg: 'Pixel 8 is waiting. Open Device notifications and enter the pairing code shown on the device.',
    },
  ],
  total: 1,
  limit: 50,
  offset: 0,
};

beforeEach(() => {
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: ['devices.read:devices:*', 'devices.write:devices:*'],
        instance_role: 'none',
      }),
    ),
    http.get('/v1/auth/me/notifications/devices', () => HttpResponse.json(DEVICES)),
  );
});

describe('DeviceNotificationsPage', () => {
  it('shows the claim card and the in-app notification list', async () => {
    renderPage();

    expect(await screen.findByRole('heading', { name: 'Claim a device' })).toBeInTheDocument();
    expect(await screen.findByText('Action needed')).toBeInTheDocument();
    expect(screen.getByText(/is waiting/)).toBeInTheDocument();
  });

  it('opens a notification and shows its details', async () => {
    renderPage();

    fireEvent.click((await screen.findByText('Action needed')).closest('button') as HTMLElement);

    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('Google Pixel 8');
    expect(dialog).toHaveTextContent('dev-1');
    expect(within(dialog).getByRole('button', { name: 'Enter claim code' })).toBeInTheDocument();
  });

  it('claims a device with the pairing code', async () => {
    let body: unknown = null;
    server.use(
      http.post('/v1/device/claim', async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ deviceId: 'dev-1' });
      }),
    );

    renderPage();

    fireEvent.change(await screen.findByLabelText('Pairing code'), {
      target: { value: 'k7qm-3x2p' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Claim device' }));

    await waitFor(() => expect(body).toEqual({ pairingCode: 'K7QM-3X2P' }));
    expect(await screen.findByText('device page')).toBeInTheDocument();
  });
});
