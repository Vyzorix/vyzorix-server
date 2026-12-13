import { describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { TelemetryChartsPage } from '@/ui/pages/telemetry/telemetry-charts-page';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';

const { server } = setupIntegrationTest();

const NOW = Date.UTC(2026, 11, 13, 14, 0);

const ESTATE = {
  devices: [
    {
      device_id: 'dev-a',
      name: 'Pixel A',
      online: true,
      has_telemetry: true,
      risk_score: 92,
      risk_tier: 'critical',
      cpu_percent: 96,
      memory_percent: 88,
      battery_level: 12,
      thermal_status: 4,
      storage_data_free_bytes: 10,
      storage_data_total_bytes: 100,
    },
    {
      device_id: 'dev-b',
      name: 'Pixel B',
      online: true,
      has_telemetry: true,
      risk_score: 40,
      risk_tier: 'medium',
      cpu_percent: 45,
      memory_percent: 55,
      battery_level: 70,
      thermal_status: 1,
      storage_data_free_bytes: 50,
      storage_data_total_bytes: 100,
    },
    {
      device_id: 'dev-c',
      name: 'Pixel C',
      online: false,
      has_telemetry: true,
      risk_score: 5,
      risk_tier: 'low',
      cpu_percent: 8,
      memory_percent: 20,
      battery_level: 95,
      thermal_status: 0,
    },
  ],
};

function historyFor(deviceId: string) {
  const base = NOW - 5 * 60_000;

  return {
    deviceId,
    entries: [0, 1, 2, 3, 4].map((index) => ({
      receivedAt: base + index * 60_000,
      cpuPercent: 60 + index * 5,
      memoryPercent: 50 + index * 4,
      thermalTemp: 40 + index,
      batteryLevel: 80 - index * 2,
      riskTier: index > 2 ? 'high' : 'low',
      riskScore: 30 + index * 10,
      thermalStatus: index > 2 ? 3 : 0,
    })),
  };
}

function stubTelemetry() {
  server.use(
    http.get('/v1/telemetry/estate', () => HttpResponse.json(ESTATE)),
    http.get('/v1/telemetry/history', ({ request }) => {
      const url = new URL(request.url);
      return HttpResponse.json(historyFor(url.searchParams.get('deviceId') ?? 'dev-a'));
    }),
  );
}

function renderPage() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
        <TelemetryChartsPage />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

describe('TelemetryChartsPage', () => {
  it('renders the six chart patterns from live data', async () => {
    stubTelemetry();
    renderPage();

    expect(await screen.findByRole('heading', { name: 'Telemetry charts' })).toBeInTheDocument();
    for (const heading of [
      'Load with thresholds',
      'Thermal',
      'State timeline',
      'Fleet snapshot',
      'CPU distribution',
      'Device sparklines',
    ]) {
      await waitFor(() => expect(screen.getAllByText(heading).length).toBeGreaterThan(0));
    }
  });

  it('summarises the highest-risk device in the KPI tiles', async () => {
    stubTelemetry();
    renderPage();

    expect((await screen.findAllByText('CPU')).length).toBeGreaterThan(0);
    expect(screen.getAllByText('Memory').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Thermal').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Battery').length).toBeGreaterThan(0);
    expect(screen.getByText(/Pixel A · last 1h/)).toBeInTheDocument();

    const select = screen.getByRole('combobox', { name: 'Focus device' }) as HTMLSelectElement;
    expect(select.value).toBe('dev-a');
  });

  it('draws the fleet heatmap, timeline and sparkline cells', async () => {
    stubTelemetry();
    renderPage();

    expect(await screen.findByRole('img', { name: 'Fleet snapshot heatmap' })).toBeInTheDocument();
    expect(
      await screen.findByRole('img', { name: 'Risk tier and thermal state over time' }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole('img', { name: 'CPU and memory with thresholds' }),
    ).toBeInTheDocument();
    expect(await screen.findByRole('img', { name: 'CPU distribution' })).toBeInTheDocument();

    expect((await screen.findAllByText('Pixel A')).length).toBeGreaterThan(0);
    expect(await screen.findByText('Risk tier')).toBeInTheDocument();
    expect(screen.getAllByText('Critical').length).toBeGreaterThan(0);
  });

  it('switches the time range', async () => {
    stubTelemetry();
    renderPage();

    const day = await screen.findByRole('radio', { name: '24h' });
    expect(day).toHaveAttribute('aria-checked', 'false');
    await userEvent.click(day);
    expect(day).toHaveAttribute('aria-checked', 'true');
    expect(await screen.findByText(/samples/)).toBeInTheDocument();
  });

  it('shows an empty state when the estate has no devices', async () => {
    server.use(http.get('/v1/telemetry/estate', () => HttpResponse.json({ devices: [] })));
    renderPage();

    expect(await screen.findByText('No devices in this estate yet.')).toBeInTheDocument();
  });

  it('surfaces an estate error with a retry', async () => {
    server.use(
      http.get('/v1/telemetry/estate', () => HttpResponse.json({ message: 'boom' }, { status: 500 })),
    );
    renderPage();

    expect(await screen.findByText('Could not load telemetry')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /try again/i })).toBeInTheDocument();
  });
});
