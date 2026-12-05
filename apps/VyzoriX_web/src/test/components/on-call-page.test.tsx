import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { OnCallPage } from '@/ui/pages/alerts/on-call/on-call-page';

const { server } = setupIntegrationTest();

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <OnCallPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  const now = Date.now();
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({ personal: [], instance: [], org: ['alerts.read:org:*', 'alerts.write:org:*'] }),
    ),
    http.get('/v1/organizations/org-1', () =>
      HttpResponse.json({ id: 'org-1', name: 'Org', slug: 'org', status: 'active' }),
    ),
    http.get('/v1/organizations/org-1/members', () => HttpResponse.json({ members: [] })),
    http.get('/v1/notifications/contact-points', () => HttpResponse.json({ contact_points: [] })),
    http.get('/v1/oncall/schedules', () =>
      HttpResponse.json({
        schedules: [
          {
            id: 'sched-1',
            name: 'Primary on-call',
            enabled: true,
            timezone: 'Europe/London',
            shifts: [
              {
                user_id: 'u1',
                user_name: 'Alice',
                user_email: 'alice@example.com',
                starts_at: now - 3_600_000,
                ends_at: now + 3_600_000,
              },
            ],
          },
        ],
      }),
    ),
    http.get('/v1/oncall/escalation-policies', () =>
      HttpResponse.json({
        policies: [
          {
            id: 'esc-1',
            name: 'Platform escalation',
            enabled: true,
            steps: [{ delay_seconds: 0, contact_point_ids: [], schedule_id: 'sched-1' }],
          },
        ],
      }),
    ),
  );
});

describe('OnCallPage', () => {
  it('shows the current on-call person and escalation chains', async () => {
    renderPage();

    expect(await screen.findByText('Primary on-call')).toBeInTheDocument();
    expect(screen.getByText(/On call: Alice/)).toBeInTheDocument();
    expect(screen.getByText('Platform escalation')).toBeInTheDocument();
    expect(screen.getByText(/0s → on-call Primary on-call/)).toBeInTheDocument();
  });
});
