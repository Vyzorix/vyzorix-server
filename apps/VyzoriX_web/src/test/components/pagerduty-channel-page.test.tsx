import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { PagerDutyChannelPage } from '@/ui/pages/profile/pagerduty-channel-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

function renderPage() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <PagerDutyChannelPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

const LINKED = {
  connections: [
    {
      id: 'pc-1',
      provider: 'pagerduty',
      label: 'Alice (acme)',
      auth_kind: 'oauth',
      account_name: 'acme',
      user_email: 'alice@acme.test',
      needs_service: true,
    },
  ],
};

beforeEach(() => {
  server.use(http.get('/v1/notifications/providers', () => HttpResponse.json({ connections: [] })));
});

describe('PagerDutyChannelPage', () => {
  it('offers an OAuth account link when not connected', async () => {
    renderPage();
    expect(await screen.findByRole('button', { name: 'Connect PagerDuty' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Service')).not.toBeInTheDocument();
  });

  it('shows the linked account and asks for a service', async () => {
    server.use(
      http.get('/v1/notifications/providers', () => HttpResponse.json(LINKED)),
      http.get('/v1/notifications/providers/pagerduty/services', () =>
        HttpResponse.json({ services: [{ id: 'P1', name: 'Platform' }] }),
      ),
    );
    renderPage();

    expect(await screen.findByText('acme')).toBeInTheDocument();
    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Choose the service that should receive alerts before an admin can pick you as a recipient.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Service')).toBeInTheDocument();
  });

  it('saves the chosen service', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.get('/v1/notifications/providers', () => HttpResponse.json(LINKED)),
      http.get('/v1/notifications/providers/pagerduty/services', () =>
        HttpResponse.json({ services: [{ id: 'P1', name: 'Platform' }] }),
      ),
      http.post('/v1/notifications/providers/pagerduty/service', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'pc-1', provider: 'pagerduty', service_id: 'P1' });
      }),
    );
    renderPage();

    const picker = await screen.findByLabelText('Service');
    await waitFor(() => expect(picker).not.toBeDisabled());
    fireEvent.click(picker);
    fireEvent.click(await screen.findByText('Platform'));

    await waitFor(() => expect(body).toEqual({ service_id: 'P1' }));
  });

  it('disconnects the linked account', async () => {
    let deleted = false;
    server.use(
      http.get('/v1/notifications/providers', () => HttpResponse.json(LINKED)),
      http.get('/v1/notifications/providers/pagerduty/services', () =>
        HttpResponse.json({ services: [] }),
      ),
      http.delete('/v1/notifications/providers/pagerduty', () => {
        deleted = true;
        return HttpResponse.json({ deleted: true });
      }),
    );
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Disconnect' }));
    await waitFor(() => expect(deleted).toBe(true));
  });
});
