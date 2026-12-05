import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { TelemetryHistoryEntry } from '@/hooks/device';
import { usePreferencesFormat } from '@/hooks/preferences';
import { DeviceCard } from './device-card';
import { DeviceMetaRow } from './device-meta-row';

export interface DeviceLocationCardProps {
  telemetry?: TelemetryHistoryEntry;
}

export function DeviceLocationCard({ telemetry }: DeviceLocationCardProps) {
  const styles = useStyles2(getStyles);
  const { formatTimestamp } = usePreferencesFormat();
  const available = telemetry?.locationAvailable === true;
  const lat = telemetry?.latitude ?? 0;
  const lon = telemetry?.longitude ?? 0;

  if (!available) {
    return (
      <DeviceCard title="Location">
        <span className={styles.muted}>
          No precise location has been reported. The device agent reports its last known fix
          when location permission is granted.
        </span>
      </DeviceCard>
    );
  }

  const mapUrl = `https://www.openstreetmap.org/?mlat=${lat}&mlon=${lon}#map=16/${lat}/${lon}`;

  return (
    <DeviceCard title="Location">
      <DeviceMetaRow label="Country" value={telemetry?.locationCountry || '—'} />
      <DeviceMetaRow label="Area" value={telemetry?.locationArea || '—'} />
      <DeviceMetaRow label="Coordinates" value={`${lat.toFixed(5)}, ${lon.toFixed(5)}`} />
      <DeviceMetaRow
        label="Accuracy"
        value={
          telemetry?.locationAccuracyM !== undefined
            ? `${Math.round(telemetry.locationAccuracyM)} m`
            : '—'
        }
      />
      <DeviceMetaRow label="Provider" value={telemetry?.locationProvider || '—'} />
      <DeviceMetaRow label="Fix time" value={formatTimestamp(telemetry?.locationAt)} />
      <a className={styles.link} href={mapUrl} target="_blank" rel="noreferrer">
        Open in maps
      </a>
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  link: css({ color: theme.colors.text.link, fontSize: theme.typography.sm.fontSize }),
});
