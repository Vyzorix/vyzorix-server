import type { DeviceDetailResult } from '@/hooks/device';
import { usePreferencesFormat } from '@/hooks/preferences';
import { DeviceCard } from './device-card';
import { DeviceMetaRow } from './device-meta-row';

export interface DeviceIdentityCardProps {
  device?: DeviceDetailResult;
}

export function DeviceIdentityCard({ device }: DeviceIdentityCardProps) {
  const { formatBytes, formatTimestamp } = usePreferencesFormat();

  return (
    <DeviceCard title="Identity and software">
      <DeviceMetaRow label="IMEI" value={device?.imei || '—'} />
      <DeviceMetaRow label="Name" value={device?.device_name || '—'} />
      <DeviceMetaRow
        label="Model"
        value={[device?.manufacturer, device?.model].filter(Boolean).join(' ') || '—'}
      />
      <DeviceMetaRow label="OS" value={device?.os_version ? `Android ${device.os_version}` : '—'} />
      <DeviceMetaRow label="App version" value={device?.app_version || '—'} />
      <DeviceMetaRow label="Build" value={device?.build_id || '—'} />
      <DeviceMetaRow label="API level" value={device?.api_level ?? '—'} />
      <DeviceMetaRow label="ABIs" value={device?.supported_abis || '—'} />
      <DeviceMetaRow label="RAM" value={device?.ram_bytes ? formatBytes(device.ram_bytes) : '—'} />
      <DeviceMetaRow
        label="Storage"
        value={device?.storage_bytes ? formatBytes(device.storage_bytes) : '—'}
      />
      <DeviceMetaRow label="Owner" value={device?.owner_name || '—'} />
      <DeviceMetaRow label="Owner email" value={device?.owner_email || '—'} />
      <DeviceMetaRow label="Registered" value={formatTimestamp(device?.registered_at)} />
    </DeviceCard>
  );
}
