import { describe, it, expect } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { KnownBrowsersSection } from '@/ui/pages/profile/known-browsers-section';
import { createTestQueryClient } from '../helpers/render-hook';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { http, HttpResponse } from 'msw';

const { server } = setupIntegrationTest();

function renderSection() {
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <KnownBrowsersSection />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

const browser = {
  id: 'fp-1',
  label: 'Chrome on macOS',
  browser: 'Chrome',
  os: 'macOS',
  last_ip: '203.0.113.10',
  first_seen_at: 1767225600000,
  last_seen_at: 1767225600000,
  trusted: false,
  blocked: false,
  current: true,
};

describe('KnownBrowsersSection', () => {
  it('lists a browser with its trust state and current marker', async () => {
    server.use(http.get(/\/auth\/devices$/, () => HttpResponse.json({ devices: [browser] })));

    renderSection();

    expect(await screen.findByText('Chrome on macOS')).toBeInTheDocument();
    expect(screen.getByText('this browser')).toBeInTheDocument();
    expect(screen.getByText('Not trusted')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Trust' })).toBeInTheDocument();
    expect(screen.getByLabelText('Trusted browsers expire after')).toBeInTheDocument();
    expect(screen.getByLabelText('Email me about new browsers')).toBeInTheDocument();
    expect(screen.getByLabelText('Show new browsers in notification history')).toBeInTheDocument();
  });

  it('forgets a browser only after confirmation', async () => {
    let deleted = false;
    server.use(
      http.get(/\/auth\/devices$/, () => HttpResponse.json({ devices: [{ ...browser, current: false }] })),
      http.delete(/\/auth\/devices\/fp-1$/, () => {
        deleted = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderSection();

    fireEvent.click(await screen.findByRole('button', { name: 'Forget' }));
    expect(await screen.findByRole('button', { name: 'Confirm forget' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Confirm forget' }));
    await waitFor(() => expect(deleted).toBe(true));
  });

  it('blocks a browser only after confirmation', async () => {
    let blocked = false;
    server.use(
      http.get(/\/auth\/devices$/, () => HttpResponse.json({ devices: [{ ...browser, current: false }] })),
      http.post(/\/auth\/devices\/fp-1\/block$/, () => {
        blocked = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderSection();

    fireEvent.click(await screen.findByRole('button', { name: 'Block' }));
    expect(await screen.findByRole('button', { name: 'Confirm block' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Confirm block' }));
    await waitFor(() => expect(blocked).toBe(true));
  });

  it('shows an unblock action for a blocked browser', async () => {
    server.use(
      http.get(/\/auth\/devices$/, () => HttpResponse.json({ devices: [{ ...browser, blocked: true }] })),
    );

    renderSection();

    expect(await screen.findByText('Blocked')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unblock' })).toBeInTheDocument();
  });
});
