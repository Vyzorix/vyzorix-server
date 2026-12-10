import { describe, it, expect, beforeEach } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { useAuthStore } from '@/stores';
import { RecoveryProvider } from '@/providers/recovery-provider';

const { server } = setupIntegrationTest();

beforeEach(() => {
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: null,
    mfaPolicyBlockedOrg: null,
    user: null,
  } as never);
});

describe('RecoveryProvider', () => {
  it('re-reads /me and invalidates cached queries when the network returns', async () => {
    let meCalls = 0;

    server.use(
      http.get(/\/auth\/me$/, () => {
        meCalls += 1;

        return HttpResponse.json({
          id: 'u1',
          email: 'u1@example.test',
          name: 'User One',
          needs_organization: false,
          organizations: [{ id: 'org-1', name: 'Acme', role: 'operator' }],
          selected_organization: { id: 'org-1', name: 'Acme', role: 'operator' },
        });
      }),
    );

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 60_000 } },
    });
    queryClient.setQueryData(['probe'], { at: 0 });

    render(
      <QueryClientProvider client={queryClient}>
        <RecoveryProvider />
      </QueryClientProvider>,
    );

    window.dispatchEvent(new Event('online'));

    await waitFor(() => expect(meCalls).toBe(1));
    await waitFor(() => expect(useAuthStore.getState().organizationId).toBe('org-1'));
    expect(queryClient.getQueryState(['probe'])?.isInvalidated).toBe(true);
  });
});
