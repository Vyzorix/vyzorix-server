import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { SecurityActivitySection } from '@/ui/pages/profile/security-activity-section';
import { createTestQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { http, HttpResponse } from 'msw';

const { server } = setupIntegrationTest();

function renderSection() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <SecurityActivitySection />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('SecurityActivitySection', () => {
  it('renders recent security events', async () => {
    server.use(
      http.get(/\/auth\/security\/activity$/, () =>
        HttpResponse.json({
          entries: [
            {
              created_at: 1767225600000,
              action: 'login_success',
              message: 'Signed in',
              result: 'success',
              ip_address: '203.0.113.5',
            },
            {
              created_at: 1767225600000,
              action: 'mfa_enabled',
              message: 'Enabled two-factor authentication',
              result: 'success',
            },
          ],
        }),
      ),
    );

    renderSection();

    expect(await screen.findByText('Signed in')).toBeInTheDocument();
    expect(screen.getByText('Enabled two-factor authentication')).toBeInTheDocument();
    expect(screen.getByText('Recent security activity')).toBeInTheDocument();
  });

  it('shows the empty state', async () => {
    server.use(http.get(/\/auth\/security\/activity$/, () => HttpResponse.json({ entries: [] })));

    renderSection();

    expect(await screen.findByText('No security activity yet.')).toBeInTheDocument();
  });
});
