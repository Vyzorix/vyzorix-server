import { describe, it, expect } from 'vitest';
import { http, HttpResponse } from 'msw';
import { waitFor } from '@testing-library/react';
import { renderHookWithQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { useChannelAvailability } from '@/hooks/notifications/use-channel-availability';

const { server } = setupIntegrationTest();

const CHANNELS = '/v1/auth/me/notifications/channels';

describe('useChannelAvailability', () => {
  it('reports a channel the server marked unavailable', async () => {
    server.use(
      http.get(CHANNELS, () =>
        HttpResponse.json({
          channels: [
            { channel: 'email', available: false, reason: 'no email provider is configured on this server' },
            { channel: 'webhook', available: true },
            { channel: 'slack', available: true },
          ],
        }),
      ),
    );

    const { result } = renderHookWithQueryClient(() => useChannelAvailability());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.isAvailable('email')).toBe(false);
    expect(result.current.emailAvailable).toBe(false);
    expect(result.current.reasonFor('email')).toContain('no email provider');
    expect(result.current.isAvailable('webhook')).toBe(true);
  });

  it('keeps actions enabled when the server reports every channel available', async () => {
    const { result } = renderHookWithQueryClient(() => useChannelAvailability());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(result.current.isAvailable('email')).toBe(true);
    expect(result.current.emailAvailable).toBe(true);
  });

  it('fails open when availability cannot be read', async () => {
    server.use(
      http.get(CHANNELS, () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })),
    );

    const { result } = renderHookWithQueryClient(() => useChannelAvailability());
    await waitFor(() => expect(result.current.isLoading).toBe(false), { timeout: 5000 });

    expect(result.current.isAvailable('email')).toBe(true);
    expect(result.current.emailAvailable).toBe(true);
  });
});
