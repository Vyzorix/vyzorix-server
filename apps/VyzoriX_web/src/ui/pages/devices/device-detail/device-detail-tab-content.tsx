import type { DeviceDetailTab } from './types';
import { DeviceOverviewTab } from '../tabs/device-overview-tab';
import { DeviceCommandsTab } from '../tabs/device-commands-tab';
import { DeviceLogsTab } from '../tabs/device-logs-tab';
import { DeviceMetricsTab } from '../tabs/device-metrics-tab';
import { DeviceTelemetryTab } from '../tabs/device-telemetry-tab';
import { DeviceDiagnosticsTab } from '../tabs/device-diagnostics-tab';
import { DeviceAppsTab } from '../tabs/device-apps-tab';
import { DeviceLauncherTab } from '../tabs/device-launcher-tab';
import { DeviceSettingsTab } from '../tabs/device-settings-tab';

export interface DeviceDetailTabContentProps {
  imei: string;
  tab: DeviceDetailTab;
  onTabChange: (tab: DeviceDetailTab) => void;
  onDeregistered: () => void;
  online?: boolean;
  isOwner?: boolean;
}

export function DeviceDetailTabContent({
  imei,
  tab,
  onTabChange,
  onDeregistered,
  online,
  isOwner = false,
}: DeviceDetailTabContentProps) {
  switch (tab) {
    case 'commands':
      return <DeviceCommandsTab imei={imei} />;
    case 'logs':
      return <DeviceLogsTab imei={imei} />;
    case 'metrics':
      return <DeviceMetricsTab imei={imei} />;
    case 'telemetry':
      return <DeviceTelemetryTab imei={imei} online={online} />;
    case 'diagnostics':
      return <DeviceDiagnosticsTab imei={imei} />;
    case 'apps':
      return <DeviceAppsTab imei={imei} />;
    case 'launcher':
      return <DeviceLauncherTab imei={imei} />;
    case 'settings':
      return <DeviceSettingsTab imei={imei} onDeregistered={onDeregistered} online={online} />;
    case 'overview':
    default:
      return <DeviceOverviewTab imei={imei} onTabChange={onTabChange} isOwner={isOwner} />;
  }
}
