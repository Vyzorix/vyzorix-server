import type { TelemetryHistoryEntry, TelemetryStatsResult } from '@/hooks/device';
import { usePreferencesFormat } from '@/hooks/preferences';
import { DeviceCard } from './device-card';
import { DeviceMetaRow } from './device-meta-row';

export interface DeviceHealthCardProps {
  telemetry?: TelemetryHistoryEntry;
  stats?: TelemetryStatsResult;
}

function value(value: number | undefined, suffix = ''): string {
  return value === undefined || value === null ? '—' : `${value}${suffix}`;
}

export function DeviceHealthCard({ telemetry, stats }: DeviceHealthCardProps) {
  const { formatTimestamp } = usePreferencesFormat();

  return (
    <DeviceCard title="Health">
      <DeviceMetaRow label="Risk score" value={value(telemetry ? telemetry.riskScore ?? 0 : undefined)} />
      <DeviceMetaRow label="Thermal" value={value(telemetry ? telemetry.thermalTemp ?? 0 : undefined, '°C')} />
      <DeviceMetaRow label="Buffer level" value={value(telemetry ? telemetry.bufferLevel ?? 0 : undefined, '%')} />
      <DeviceMetaRow label="Latest sample" value={formatTimestamp(telemetry?.receivedAt)} />
      <DeviceMetaRow
        label="Risk avg / min / max"
        value={`${value(stats?.riskScore?.avg)} / ${value(stats?.riskScore?.min)} / ${value(
          stats?.riskScore?.max,
        )}`}
      />
      <DeviceMetaRow
        label="Thermal avg / min / max"
        value={`${value(stats?.thermalTemp?.avg, '°C')} / ${value(
          stats?.thermalTemp?.min,
          '°C',
        )} / ${value(stats?.thermalTemp?.max, '°C')}`}
      />
    </DeviceCard>
  );
}
