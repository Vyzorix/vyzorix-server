export * from './use-devices';
export * from './use-device-overview';

// Wire/domain types the device UI renders. Re-exported here so UI imports go
// through the hooks layer instead of reaching into the API client directly.
export type {
  ConnectionStatusResult,
  DashboardStats,
  DeviceDetailResult,
  DeviceEvent,
  DeviceListItem,
  DeviceSettingsResult,
  TelemetryEntry,
  TelemetryHistoryEntry,
  TelemetryStatsResult,
  UserThresholds,
} from '@vyzorix/api-client';
