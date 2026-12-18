import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { AuditPolicyTab } from '@/ui/pages/organization-settings/audit-policy-tab';

const { server } = setupIntegrationTest();

function capabilitiesHandler(org: string[]) {
  return http.get(/me\/capabilities/, () => HttpResponse.json({ personal: [], instance: [], org }));
}

function renderTab() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <AuditPolicyTab />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    sessionChecked: true,
    organizationId: 'org-1',
    user: { id: 'admin-1', email: 'admin@example.test', name: 'Admin' },
  } as never);
});

describe('AuditPolicyTab', () => {
  it('verifies the chain on request and reports the outcome', async () => {
    server.use(
      capabilitiesHandler(['audit.read:org:*']),
      http.get(/\/organizations\/org-1\/audit\/export\/requests$/, () =>
        HttpResponse.json({ requests: [] }),
      ),
      http.get(/\/organizations\/org-1\/audit\/verify$/, () =>
        HttpResponse.json({ ok: true, checked: 12 }),
      ),
    );

    renderTab();

    fireEvent.click(await screen.findByRole('button', { name: 'Verify the audit chain' }));

    expect(await screen.findByText('Verified 12 entries')).toBeInTheDocument();
  });

  it('lists pending export requests and approves one by id', async () => {
    let approvedUrl = '';
    server.use(
      capabilitiesHandler(['audit.read:org:*']),
      http.get(/\/organizations\/org-1\/audit\/export\/requests$/, () =>
        HttpResponse.json({
          requests: [
            {
              id: 'req-1',
              status: 'pending',
              requested_by: 'admin-2',
              created_at: Date.now(),
              expires_at: Date.now() + 86400000,
            },
          ],
        }),
      ),
      http.post(/\/organizations\/org-1\/audit\/export\/requests\/([^/]+)\/approve$/, ({ request }) => {
        approvedUrl = request.url;
        return HttpResponse.json({ success: true });
      }),
    );

    renderTab();

    const approve = await screen.findByRole('button', { name: 'Approve' });
    fireEvent.click(approve);

    await waitFor(() => expect(approvedUrl).toContain('/audit/export/requests/req-1/approve'));
  });

  it('refuses to offer approval of your own request', async () => {
    server.use(
      capabilitiesHandler(['audit.read:org:*']),
      http.get(/\/organizations\/org-1\/audit\/export\/requests$/, () =>
        HttpResponse.json({
          requests: [
            {
              id: 'req-2',
              status: 'pending',
              requested_by: 'admin-1',
              created_at: Date.now(),
              expires_at: Date.now() + 86400000,
            },
          ],
        }),
      ),
    );

    renderTab();

    const own = await screen.findByRole('button', { name: 'Awaiting another administrator' });
    expect(own).toBeDisabled();
  });
});
