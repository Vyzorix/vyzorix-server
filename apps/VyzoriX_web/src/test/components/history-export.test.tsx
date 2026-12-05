import { describe, it, expect, beforeEach, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { AlertHistory } from '@/ui/pages/alerts/history/alert-history';

const { server } = setupIntegrationTest();

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <AlertHistory />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
  server.use(
    http.get('/v1/alerts/rules', () =>
      HttpResponse.json({ rules: [{ id: 'rule-1', name: 'Offline tablets' }] }),
    ),
    http.get('/v1/alerts/history', () =>
      HttpResponse.json({
        events: [
          {
            id: 'evt-1',
            rule_id: 'rule-1',
            rule_name: 'Offline tablets',
            severity: 'critical',
            labels: { device_class: 'tablet' },
            from_state: 'inactive',
            to_state: 'firing',
            value: 2,
            reason: 'threshold breached',
            created_at: Date.now(),
          },
        ],
      }),
    ),
  );
});

describe('AlertHistory export', () => {
  it('downloads the CSV from the export endpoint', async () => {
    let exported = false;
    server.use(
      http.get('/v1/alerts/history/export', () => {
        exported = true;
        return HttpResponse.text('time,rule_id,rule_name\n2026-01-01,rule-1,Offline tablets\n', {
          headers: { 'Content-Type': 'text/csv' },
        });
      }),
    );
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn(() => 'blob:alert-history'),
    });
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      value: vi.fn(),
    });

    renderPage();
    await screen.findByText('Offline tablets');

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Export CSV' }));
    });

    await waitFor(() => expect(exported).toBe(true));
  });
});
