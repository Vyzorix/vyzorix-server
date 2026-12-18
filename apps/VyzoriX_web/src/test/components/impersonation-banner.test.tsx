import { beforeEach, describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { ImpersonationBanner } from '@/ui/components/shared/impersonation-banner';

const { server } = setupIntegrationTest();

function renderBanner() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <ImpersonationBanner />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, sessionChecked: true, organizationId: 'org-1' } as never);
});

describe('ImpersonationBanner', () => {
  it('names the subject and the reason when the session is impersonating', async () => {
    server.use(
      http.get(/\/auth\/impersonation$/, () =>
        HttpResponse.json({
          active: true,
          subject_email: 'member@example.test',
          reason: 'investigate a failed command',
          expires_at: Date.now() + 15 * 60 * 1000,
        }),
      ),
    );

    renderBanner();

    expect(await screen.findByText(/Break-glass session/)).toBeInTheDocument();
    expect(screen.getByText(/member@example\.test/)).toBeInTheDocument();
    expect(screen.getByText(/investigate a failed command/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'End impersonation' })).toBeInTheDocument();
  });

  it('renders nothing for an ordinary session', async () => {
    server.use(http.get(/\/auth\/impersonation$/, () => HttpResponse.json({ active: false })));

    const { container } = renderBanner();

    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });
});
