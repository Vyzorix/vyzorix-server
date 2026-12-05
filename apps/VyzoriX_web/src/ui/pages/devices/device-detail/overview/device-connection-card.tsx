import type { ConnectionStatusResult } from '@/hooks/device';
import { usePreferencesFormat } from '@/hooks/preferences';
import { DeviceCard } from './device-card';
import { DeviceMetaRow } from './device-meta-row';

export interface DeviceConnectionCardProps {
  status?: {
    online?: boolean;
    last_seen?: number;
    device_class?: string;
    app_version?: string;
  };
  connection?: ConnectionStatusResult;
}

export function DeviceConnectionCard({ status, connection }: DeviceConnectionCardProps) {
  const { formatTimestamp } = usePreferencesFormat();

  return (
    <DeviceCard title="Connection">
      <DeviceMetaRow label="State" value={connection?.online ?? status?.online ? 'Online' : 'Offline'} />
      <DeviceMetaRow label="Last seen" value={formatTimestamp(status?.last_seen)} />
      <DeviceMetaRow label="Transport" value={connection?.status || '—'} />
      <DeviceMetaRow label="Device class" value={status?.device_class || '—'} />
      <DeviceMetaRow label="App version" value={status?.app_version || '—'} />
    </DeviceCard>
  );
}
