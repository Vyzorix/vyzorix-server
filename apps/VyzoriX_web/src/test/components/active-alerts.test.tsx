import { describe, it, expect, beforeEach, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { ActiveAlerts } from '@/ui/pages/alerts/active/active-alerts';

const { server } = setupIntegrationTest();

const INSTANCE = {
  id: 'rule-1.dGFibGV0fA',
  rule_id: 'rule-1',
  rule_name: 'Offline tablets',
  severity: 'critical',
  labels: { device_class: 'tablet' },
  state: 'firing',
  value: 2,
  since: Date.now() - 60_000,
  evaluated_at: Date.now(),
  acknowledged_at: 0,
  acknowledged_by: '',
  silenced_until: 0,
};

function renderPage(onFilterChange = vi.fn()) {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <ActiveAlerts onFilterChange={onFilterChange} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
  return onFilterChange;
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1', user: { id: 'user-1', name: 'Test User', email: 'test@vyzorix.com' } } as never);
  server.use(
    http.get('/v1/organizations/org-1', () =>
      HttpResponse.json({ id: 'org-1', name: 'Org', slug: 'org', status: 'active' }),
    ),
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: ['alerts.read:org:*', 'alerts.write:org:*'],
      }),
    ),
    http.get('/v1/alerts/instances', () =>
      HttpResponse.json({ instances: [INSTANCE], total: 1 }),
    ),
    http.get('/v1/alerts/rules', () =>
      HttpResponse.json({ rules: [{ id: 'rule-1', name: 'Offline tablets' }] }),
    ),
    http.get('/v1/alerts/silences', () => HttpResponse.json({ silences: [] })),
    http.get('/v1/devices', () => HttpResponse.json({ devices: [], total: 0 })),
  );
});

describe('ActiveAlerts', () => {
  it('renders active instances and reports filter changes', async () => {
    const onFilterChange = renderPage();

    expect(await screen.findByText('Offline tablets')).toBeInTheDocument();
    expect(screen.getByText('device_class=tablet')).toBeInTheDocument();
    expect(screen.getByText('firing')).toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText('Search rule or label'), {
      target: { value: 'tablet' },
    });
    expect(onFilterChange).toHaveBeenCalledWith({ search: 'tablet' });
  });

  it('acknowledges an instance', async () => {
    let acknowledged = false;
    server.use(
      http.post(/\/v1\/alerts\/instances\/[^/]+\/acknowledge/, () => {
        acknowledged = true;
        return HttpResponse.json({ success: true });
      }),
    );

    renderPage();
    await screen.findByText('Offline tablets');

    await act(async () => {
      fireEvent.click(await screen.findByRole('button', { name: 'Acknowledge' }));
    });

    await waitFor(() => expect(acknowledged).toBe(true));
  });

  it('searches devices on the server instead of a fixed page', async () => {
    let searchParam: string | null = null;
    server.use(
      http.get('/v1/devices', ({ request }) => {
        searchParam = new URL(request.url).searchParams.get('search');
        return HttpResponse.json({
          devices: [{ id: 'device-1', device_name: 'Tablet A', imei: '123456789012345' }],
          total: 1,
        });
      }),
    );

    renderPage();
    await screen.findByText('Offline tablets');

    fireEvent.change(screen.getByLabelText('Search devices'), {
      target: { value: 'tablet' },
    });

    await waitFor(() => expect(searchParam).toBe('tablet'));
  });

  it('assigns an instance to the current user', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post(/\/v1\/alerts\/instances\/[^/]+\/assign/, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ success: true });
      }),
    );

    renderPage();
    await screen.findByText('Offline tablets');

    await act(async () => {
      fireEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({ user_id: 'user-1' });
  });

  it('creates an instance silence from the dialog', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post(/\/v1\/alerts\/instances\/[^/]+\/silence/, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'silence-1', ...body }, { status: 201 });
      }),
    );

    renderPage();
    await screen.findByText('Offline tablets');

    fireEvent.click(await screen.findByRole('button', { name: 'Silence' }));
    fireEvent.change(await screen.findByPlaceholderText('Maintenance window'), {
      target: { value: 'Maintenance window' },
    });

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create silence' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    const payload = body as unknown as Record<string, unknown>;
    expect(payload).toMatchObject({ reason: 'Maintenance window' });
    expect(typeof payload.ends_at).toBe('number');
  });
});
