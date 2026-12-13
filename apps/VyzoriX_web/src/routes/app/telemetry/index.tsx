import { createFileRoute } from '@tanstack/react-router';
import { EstateTelemetryPage } from '@/ui/pages/telemetry/estate-telemetry-page';
import { TelemetryChartsPage } from '@/ui/pages/telemetry/telemetry-charts-page';

interface TelemetrySearch {
  imei?: string;
  tab?: 'overview' | 'charts';
}

function TelemetryRoute() {
  const { imei, tab } = Route.useSearch();
  if (!imei && tab === 'charts') return <TelemetryChartsPage />;

  return <EstateTelemetryPage imei={imei} />;
}

export const Route = createFileRoute('/app/telemetry/')({
  validateSearch: (search: Record<string, unknown>): TelemetrySearch => ({
    imei: typeof search.imei === 'string' ? search.imei : undefined,
    tab: search.tab === 'charts' ? 'charts' : undefined,
  }),
  component: TelemetryRoute,
});
