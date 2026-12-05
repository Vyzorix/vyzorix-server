import { describe, it, expect, beforeEach } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { PolicyForm } from '@/ui/pages/alerts/routing/policy-form';
import type { NotificationPolicy } from '@/hooks/alerts';

const { server } = setupIntegrationTest();

function renderForm(policy?: NotificationPolicy) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <PolicyForm isOpen policy={policy} onClose={() => undefined} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  server.use(
    http.get('/v1/alerts/rules', () => HttpResponse.json({ rules: [] })),
    http.get('/v1/oncall/escalation-policies', () => HttpResponse.json({ policies: [] })),
    http.get('/v1/notifications/contact-points', () =>
      HttpResponse.json({
        contact_points: [
          {
            id: 'cp-1',
            name: 'Platform on-call',
            channel: 'webhook',
            config: { url: 'https://hooks.example.com/x' },
            enabled: true,
          },
        ],
      }),
    ),
  );
});

describe('PolicyForm', () => {
  it('creates a policy with severity and destination matchers', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post('/v1/notifications/policies', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'policy-1', ...body }, { status: 201 });
      }),
    );

    renderForm();

    fireEvent.change(screen.getAllByRole('textbox')[0]!, { target: { value: 'Critical to on-call' } });
    fireEvent.click(screen.getByLabelText('Critical'));
    fireEvent.click(await screen.findByLabelText('Platform on-call (webhook)'));

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create policy' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({
      name: 'Critical to on-call',
      enabled: true,
      severities: ['critical'],
      contact_point_ids: ['cp-1'],
    });
  });

  it('refuses an enabled policy with no destination', async () => {
    renderForm();

    fireEvent.change(screen.getAllByRole('textbox')[0]!, { target: { value: 'No destination' } });

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create policy' }));
    });

    expect(await screen.findByText('An enabled policy needs at least one contact point.')).toBeInTheDocument();
  });
});

describe('PolicyForm stale and empty matchers', () => {
  it('requires a value for every match label', async () => {
    renderForm();

    fireEvent.change(screen.getAllByRole('textbox')[0]!, { target: { value: 'Matcher without value' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add matcher' }));
    fireEvent.change(await screen.findByLabelText('Match labels key'), { target: { value: 'team' } });
    fireEvent.click(await screen.findByLabelText('Platform on-call (webhook)'));

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create policy' }));
    });

    expect(await screen.findByText('Match label "team" needs a value.')).toBeInTheDocument();
  });

  it('lets the operator remove a destination that no longer exists', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.patch('/v1/notifications/policies/policy-1', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'policy-1', ...body }, { status: 200 });
      }),
    );

    renderForm({
      id: 'policy-1',
      name: 'Stale destination',
      enabled: true,
      contact_point_ids: ['cp-gone'],
      severities: ['critical'],
    });

    expect(await screen.findByText(/Contact point cp-gone no longer exists/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    fireEvent.click(await screen.findByLabelText('Platform on-call (webhook)'));

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save policy' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({ contact_point_ids: ['cp-1'] });
  });
});
