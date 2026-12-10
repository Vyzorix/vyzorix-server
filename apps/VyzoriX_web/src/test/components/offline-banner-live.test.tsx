import { describe, it, expect, beforeAll, afterAll, afterEach, beforeEach, vi } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { resetClientState, authContext } from '@vyzorix/api-client';
import { getLogs } from '@/generated-rq/logs/logs';
import { createVyzorMswServer } from '@/test/msw/vyzor-msw-server';
import { useConnectivityStore } from '@/stores/connectivity-store';
import { OfflineBanner } from '@/ui/components/connectivity/offline-banner';

const server = createVyzorMswServer();

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

beforeEach(() => {
  vi.stubEnv('VITE_API_URL', '');
  vi.stubEnv('VITE_REST_WITH_CREDENTIALS', 'false');
  resetClientState();
  authContext.clear();
  useConnectivityStore.setState({ isOnline: true, serverReachable: true, checked: true, queueSize: 0, queuedRequests: [], isChecking: false });
});

function renderBanner() {
  return render(
    <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
      <OfflineBanner />
    </ThemeContext.Provider>,
  );
}

describe('unreachable banner appears from real request failures', () => {
  it('shows when a request cannot reach the server', async () => {
    renderBanner();
    expect(screen.queryByText('Cannot reach the Vyzorix server')).not.toBeInTheDocument();

    server.use(http.get('/v1/logs', () => HttpResponse.error()));

    await act(async () => {
      await getLogs({ scope: 'personal' }).catch(() => undefined);
    });

    expect(await screen.findByText('Cannot reach the Vyzorix server')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /retry now/i })).toBeInTheDocument();
  });

  it('does not show for a server error, because the server answered', async () => {
    renderBanner();
    server.use(http.get('/v1/logs', () => HttpResponse.json({ code: 'INTERNAL', message: 'boom' }, { status: 500 })));

    await act(async () => {
      await getLogs({ scope: 'personal' }).catch(() => undefined);
    });

    expect(screen.queryByText('Cannot reach the Vyzorix server')).not.toBeInTheDocument();
    expect(screen.queryByText('No network — you are offline')).not.toBeInTheDocument();
  });

  it('clears when a later request reaches the server again', async () => {
    renderBanner();
    server.use(http.get('/v1/logs', () => HttpResponse.error()));

    await act(async () => {
      await getLogs({ scope: 'personal' }).catch(() => undefined);
    });
    expect(await screen.findByText('Cannot reach the Vyzorix server')).toBeInTheDocument();

    server.resetHandlers();
    server.use(http.get('/v1/logs', () => HttpResponse.json({ entries: [], has_more: false, scope: 'personal' })));

    await act(async () => {
      await getLogs({ scope: 'personal' });
    });

    expect(await screen.findByText('Server reachable again')).toBeInTheDocument();
    expect(screen.queryByText('Cannot reach the Vyzorix server')).not.toBeInTheDocument();
    expect(screen.queryByText('No network — you are offline')).not.toBeInTheDocument();
  });
});
