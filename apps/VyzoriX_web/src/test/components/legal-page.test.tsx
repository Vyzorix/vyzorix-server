import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { LegalPage } from '@/ui/pages/legal/legal-page';

const { server } = setupIntegrationTest();

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <LegalPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('LegalPage', () => {
  it('renders the published documents without a session', async () => {
    server.use(
      http.get(/\/legal$/, () =>
        HttpResponse.json({
          instance_admin: {
            name: 'Acme Devices Ltd',
            contact_email: 'legal@acme.example',
            jurisdiction: 'England and Wales',
            dpa_link: 'https://acme.example/dpa',
            updated_at: 1,
          },
          documents: [
            {
              kind: 'terms',
              version: '3',
              title: 'Terms of service',
              body_md: 'Use the devices you are authorized to use.',
              effective_at: 1,
              updated_at: 1,
            },
            {
              kind: 'privacy',
              version: '2',
              title: 'Privacy policy',
              body_md: 'We process device telemetry to run the service.',
              effective_at: 1,
              updated_at: 1,
            },
          ],
        }),
      ),
    );

    renderPage();

    expect(await screen.findByText('Terms of service')).toBeInTheDocument();
    expect(screen.getByText('Use the devices you are authorized to use.')).toBeInTheDocument();
    expect(screen.getByText('Privacy policy')).toBeInTheDocument();
    expect(screen.getByText(/Version 3 · effective/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to sign in' })).toHaveAttribute(
      'href',
      '/login',
    );
  });

  it('explains when the instance admin has not published anything', async () => {
    server.use(http.get(/\/legal$/, () => HttpResponse.json({ documents: [] })));

    renderPage();

    expect(await screen.findByText('No documents published yet')).toBeInTheDocument();
  });
});
