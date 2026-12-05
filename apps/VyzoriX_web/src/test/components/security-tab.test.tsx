import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { SecurityTab } from '@/ui/pages/profile/security-tab';
import { usePreferencesStore, PREFERENCE_DEFAULTS } from '@/stores/preferences-store';
import { createTestQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { useAuthStore } from '@/stores';
import { http, HttpResponse } from 'msw';

const { server } = setupIntegrationTest();

function renderTab() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <SecurityTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  localStorage.clear();
  usePreferencesStore.setState({ ...PREFERENCE_DEFAULTS });
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-test-1' } as never);
});

describe('SecurityTab', () => {
  it('renders the sessions and step-up groups', () => {
    renderTab();
    expect(screen.getByRole('heading', { name: 'Sessions' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Step-up verification' })).toBeInTheDocument();
  });

  it('links to the security activity page', () => {
    renderTab();
    expect(screen.getByRole('heading', { name: 'Security activity' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'View activity' })).toBeInTheDocument();
  });

  it('shows the idle-timeout control', () => {
    renderTab();
    expect(screen.getByLabelText('Sign out after inactivity')).toBeInTheDocument();
  });

  it('renders the step-up action checklist', () => {
    renderTab();
    expect(screen.getByRole('heading', { name: 'Step-up verification' })).toBeInTheDocument();
    expect(screen.getByLabelText('API keys')).toBeEnabled();
    expect(screen.getByLabelText('Sessions')).toBeEnabled();
    expect(screen.getByLabelText('Destructive actions')).toBeEnabled();
  });

  it('disables the checklist when the organisation enforces it', async () => {
    server.use(
      http.get(/\/me\/preferences$/, () =>
        HttpResponse.json({
          preferences: {},
          theme: 'dark',
          resolved: {},
          sources: {
            step_up_actions: { value: ['api-keys'], source: 'organization', enforced: true },
          },
        }),
      ),
    );

    renderTab();

    expect(await screen.findByText('Managed by your organisation')).toBeInTheDocument();
    expect(screen.getByLabelText('API keys')).toBeDisabled();
    expect(screen.getByLabelText('Sessions')).toBeDisabled();
  });

  it('shows the current session and an organisation-enforced idle timeout', async () => {
    server.use(
      http.get(/\/me\/preferences$/, () =>
        HttpResponse.json({
          preferences: {},
          theme: 'dark',
          resolved: {},
          sources: {
            idle_timeout_minutes: { value: 15, source: 'organization', enforced: true },
          },
        }),
      ),
      http.get(/\/auth\/session$/, () =>
        HttpResponse.json({
          id: 'session-test-1',
          user_id: 'user-test-1',
          ip_address: '192.168.1.1',
          user_agent: 'Mozilla/5.0 Chrome',
          created_at: 1767225600000,
          last_activity_at: 1767225600000,
          expires_at: 1767312000000,
          idle_timeout_minutes: 15,
          idle_expires_at: 1767226500000,
          mfa_verified_at: 1767225600000,
          is_current: true,
        }),
      ),
    );

    renderTab();

    expect(await screen.findByRole('heading', { name: 'This session' })).toBeInTheDocument();
    expect((await screen.findAllByText('Managed by your organisation')).length).toBeGreaterThan(0);
    expect(screen.getByLabelText('Sign out after inactivity')).toBeDisabled();
    expect((await screen.findAllByText('15 minutes')).length).toBeGreaterThan(0);
  });
});
