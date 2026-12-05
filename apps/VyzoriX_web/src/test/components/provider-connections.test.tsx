import { describe, it, expect, beforeEach } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { ProviderConnectModal } from '@/ui/pages/profile/provider-connect-modal';
import { ContactPointForm } from '@/ui/pages/alerts/components/contact-point-form';

const { server } = setupIntegrationTest();

function renderModal() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <ProviderConnectModal open onClose={() => undefined} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

function renderContactPointForm() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <ContactPointForm
          isOpen
          point={{
            id: 'cp-1',
            name: 'Opsgenie on-call',
            channel: 'opsgenie',
            config: { members: '[]' },
            enabled: true,
          }}
          onClose={() => undefined}
        />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  server.use(
    http.get('/v1/auth/me/notifications/channels', () =>
      HttpResponse.json({
        channels: [
          { channel: 'email', available: true },
          { channel: 'webhook', available: true },
          { channel: 'slack', available: true },
          { channel: 'pagerduty', available: true },
          { channel: 'opsgenie', available: true },
        ],
      }),
    ),
    http.get('/v1/notifications/providers/opsgenie/members', () =>
      HttpResponse.json({
        members: [{ user_id: 'u1', label: 'Alice', provider: 'opsgenie' }],
      }),
    ),
  );
});

describe('Paging provider connections', () => {
  it('connects a provider with a key', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post('/v1/notifications/providers/opsgenie', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'pc-1', provider: 'opsgenie', label: 'Alice' }, { status: 201 });
      }),
    );

    renderModal();
    fireEvent.change(screen.getByPlaceholderText('GenieKey'), { target: { value: 'genie-key' } });

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({ secret: 'genie-key' });
  });

  it('assigns a paging contact point to a connected member', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.patch('/v1/notifications/contact-points/cp-1', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'cp-1' });
      }),
    );

    renderContactPointForm();
    fireEvent.click(await screen.findByLabelText('Alice'));

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save contact point' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({
      channel: 'opsgenie',
      config: { members: '["u1"]' },
    });
  });
});
