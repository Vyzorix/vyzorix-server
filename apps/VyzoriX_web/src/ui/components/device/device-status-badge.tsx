import { Tag, type IconName } from '@vyzorix/ui';

export interface DeviceStatusBadgeProps {
  online?: boolean;
  status?: string;
}

export interface DeviceStatusView {
  label: string;
  icon: IconName;
}

export function deviceStatusView(device: { online?: boolean; status?: string }): DeviceStatusView {
  if (device.status === 'pending') return { label: 'Pending', icon: 'clock' };
  if (device.online) return { label: 'Online', icon: 'check-circle' };
  return { label: 'Offline', icon: 'x-circle' };
}

export function DeviceStatusBadge({ online, status }: DeviceStatusBadgeProps) {
  const view = deviceStatusView({ online, status });
  return <Tag name={view.label} icon={view.icon} />;
}
