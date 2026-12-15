import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { DataRequestsTab } from '@/ui/pages/organization-settings/data-requests-tab';

const { server } = setupIntegrationTest();

function renderTab() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <DataRequestsTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, sessionChecked: true, organizationId: 'org-1' } as never);
});

describe('DataRequestsTab', () => {
  it('renders the pending queue and anonymises with the resolution note', async () => {
    let resolveBody: unknown;
    let resolveUrl = '';
    server.use(
      http.get(/\/organizations\/org-1\/privacy\/erasure-requests$/, () =>
        HttpResponse.json({
          requests: [
            {
              id: 'era-1',
              status: 'pending',
              user_id: 'user-9',
              reason: 'leaving the company',
              requested_at: Date.now(),
            },
          ],
        }),
      ),
      http.post(
        /\/organizations\/org-1\/privacy\/erasure-requests\/([^/]+)\/resolve$/,
        async ({ request }) => {
          resolveUrl = request.url;
          resolveBody = await request.json();
          return HttpResponse.json({ success: true });
        },
      ),
    );

    renderTab();

    expect(await screen.findByText(/Member user-9/)).toBeInTheDocument();
    expect(screen.getByText(/leaving the company/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Resolution for era-1'), {
      target: { value: 'approved by DPO' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Anonymise' }));

    await waitFor(() => expect(resolveUrl).toContain('/privacy/erasure-requests/era-1/resolve'));
    expect(resolveBody).toEqual({ status: 'anonymised', resolution: 'approved by DPO' });
  });

  it('shows a resolved request instead of actions', async () => {
    server.use(
      http.get(/\/organizations\/org-1\/privacy\/erasure-requests$/, () =>
        HttpResponse.json({
          requests: [
            {
              id: 'era-2',
              status: 'rejected',
              user_id: 'user-9',
              resolution: 'not needed',
              requested_at: Date.now(),
              processed_at: Date.now(),
            },
          ],
        }),
      ),
    );

    renderTab();

    expect(await screen.findByText('rejected')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Anonymise' })).not.toBeInTheDocument();
  });
});
