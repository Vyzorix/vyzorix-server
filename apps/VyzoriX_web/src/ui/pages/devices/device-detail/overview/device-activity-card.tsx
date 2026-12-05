import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { DeviceEvent } from '@/hooks/device';
import { usePreferencesFormat } from '@/hooks/preferences';
import { DeviceCard } from './device-card';

export interface DeviceActivityCardProps {
  events?: DeviceEvent[];
}

export function DeviceActivityCard({ events }: DeviceActivityCardProps) {
  const styles = useStyles2(getStyles);
  const { formatTimestamp } = usePreferencesFormat();

  return (
    <DeviceCard title="Recent activity">
      {events && events.length > 0 ? (
        <ol className={styles.list}>
          {events.map((event) => (
            <li key={event.id ?? `${event.timestamp}-${event.type}`} className={styles.item}>
              <span className={styles.type}>{event.type ?? 'event'}</span>
              <span className={styles.meta}>
                {formatTimestamp(event.created_at ?? event.timestamp)}
                {event.severity ? ` · ${event.severity}` : ''}
              </span>
            </li>
          ))}
        </ol>
      ) : (
        <span className={styles.empty}>No recent events.</span>
      )}
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 }),
  item: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  type: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  empty: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
