import { Page } from '@/ui/components/layout';
import { DeviceTelemetryTab } from '@/ui/pages/devices/tabs/device-telemetry-tab';
import { TelemetryChartsPage } from './telemetry-charts-page';

export interface EstateTelemetryPageProps {
  imei?: string;
}

/**
 * `/app/telemetry` lands on the fleet dashboard; `?imei=` drills into one device's
 * detailed telemetry tab.
 */
export function EstateTelemetryPage({ imei }: EstateTelemetryPageProps) {
  if (imei) {
    return (
      <Page title="Telemetry" subTitle={`Device ${imei}`}>
        <DeviceTelemetryTab imei={imei} />
      </Page>
    );
  }

  return <TelemetryChartsPage />;
}
