export type DeviceDetailTab =
  | 'overview'
  | 'commands'
  | 'logs'
  | 'metrics'
  | 'telemetry'
  | 'diagnostics'
  | 'apps'
  | 'launcher'
  | 'settings';

export const DEVICE_DETAIL_TABS: { value: DeviceDetailTab; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'commands', label: 'Commands' },
  { value: 'logs', label: 'Logs' },
  { value: 'metrics', label: 'Metrics' },
  { value: 'telemetry', label: 'Telemetry' },
  { value: 'diagnostics', label: 'Diagnostics' },
  { value: 'apps', label: 'Apps' },
  { value: 'launcher', label: 'Launcher' },
  { value: 'settings', label: 'Settings' },
];

export function isDeviceDetailTab(value: string | undefined): value is DeviceDetailTab {
  return DEVICE_DETAIL_TABS.some((tab) => tab.value === value);
}

export interface DeviceDetailPageProps {
  imei: string;
  tab: DeviceDetailTab;
  onTabChange: (tab: DeviceDetailTab) => void;
}
