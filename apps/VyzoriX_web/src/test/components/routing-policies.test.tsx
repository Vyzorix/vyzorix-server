import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { RoutingPolicies } from '@/ui/pages/alerts/routing/routing-policies';

const { server } = setupIntegrationTest();

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <RoutingPolicies />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  server.use(
    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: ['alerts.read:org:*', 'settings.read:org:*', 'settings.write:org:*'],
      }),
    ),
    http.get('/v1/alerts/rules', () =>
      HttpResponse.json({ rules: [{ id: 'rule-1', name: 'CPU high', severity: 'critical' }] }),
    ),
    http.get('/v1/oncall/escalation-policies', () => HttpResponse.json({ policies: [] })),
    http.get('/v1/notifications/contact-points', () =>
      HttpResponse.json({
        contact_points: [
          { id: 'cp-1', name: 'Platform on-call', channel: 'webhook', config: {}, enabled: true },
        ],
      }),
    ),
    http.get('/v1/notifications/policies', () =>
      HttpResponse.json({
        policies: [
          {
            id: 'policy-1',
            name: 'Critical to on-call',
            enabled: true,
            order: 0,
            rule_id: 'rule-1',
            severities: ['critical'],
            match_labels: { team: 'platform' },
            contact_point_ids: ['cp-1'],
          },
        ],
      }),
    ),
  );
});

describe('RoutingPolicies', () => {
  it('renders the matcher summary and destination name', async () => {
    renderPage();

    expect(await screen.findByText('Critical to on-call')).toBeInTheDocument();
    expect(screen.getByText('CPU high')).toBeInTheDocument();
    expect(screen.getByText('critical')).toBeInTheDocument();
    expect(screen.getByText('team=platform')).toBeInTheDocument();
    expect(screen.getByText('Platform on-call')).toBeInTheDocument();
  });

  it('explains the first-match and catch-all behaviour', async () => {
    renderPage();
    expect(await screen.findByText('How routing works')).toBeInTheDocument();
  });
});
