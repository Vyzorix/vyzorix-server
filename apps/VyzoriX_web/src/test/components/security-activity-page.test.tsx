import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider, createMemoryHistory, createRootRoute, createRouter } from '@tanstack/react-router';
import { OverlayProvider, ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { SecurityActivityPage } from '@/ui/pages/profile/security-activity-page';

const { server } = setupIntegrationTest();

function renderPage() {
  const rootRoute = createRootRoute({ component: () => <SecurityActivityPage /> });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/app/profile/security/activity'] }),
  });

  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <OverlayProvider mode="auto">
          <RouterProvider router={router} />
        </OverlayProvider>
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('SecurityActivityPage', () => {
  it('renders the full timeline with a way back to security', async () => {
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
          ],
        }),
      ),
    );

    renderPage();

    expect(await screen.findByRole('heading', { name: 'Security activity' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Back to security' })).toBeInTheDocument();
    expect(await screen.findByText('Signed in')).toBeInTheDocument();
  });
});
