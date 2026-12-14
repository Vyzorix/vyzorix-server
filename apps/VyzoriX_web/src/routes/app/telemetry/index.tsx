import { createFileRoute } from '@tanstack/react-router';
import { EstateTelemetryPage } from '@/ui/pages/telemetry/estate-telemetry-page';

interface TelemetrySearch {
  imei?: string;
}

function TelemetryRoute() {
  const { imei } = Route.useSearch();

  return <EstateTelemetryPage imei={imei} />;
}

export const Route = createFileRoute('/app/telemetry/')({
  validateSearch: (search: Record<string, unknown>): TelemetrySearch => ({
    imei: typeof search.imei === 'string' ? search.imei : undefined,
  }),
  component: TelemetryRoute,
});
