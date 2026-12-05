import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { AlertHistoryEvent } from '@/hooks/alerts';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { AlertStateBadge } from './alert-state-badge';
import { AlertSeverityBadge } from './alert-severity-badge';
import { KeyValueFacts } from './key-value-facts';
import { formatAlertValue } from '../format';

export function AlertHistoryTimeline({ events }: { events: AlertHistoryEvent[] }) {
  const styles = useStyles2(getStyles);

  if (events.length === 0) {
    return <span className={styles.muted}>No transitions yet.</span>;
  }

  return (
    <ol className={styles.list}>
      {events.map((event) => (
        <li key={event.id} className={styles.item}>
          <div className={styles.head}>
            <span className={styles.time}>{formatDateTime(event.created_at)}</span>
            <span className={styles.rule}>{event.rule_name || event.rule_id}</span>
            <AlertSeverityBadge severity={event.severity} />
          </div>
          <div className={styles.transition}>
            <AlertStateBadge state={event.from_state} />
            <span className={styles.arrow}>→</span>
            <AlertStateBadge state={event.to_state} />
            <span className={styles.value}>{formatAlertValue(event.value)}</span>
          </div>
          {event.reason ? <span className={styles.reason}>{event.reason}</span> : null}
          {event.labels && Object.keys(event.labels).length > 0 ? (
            <KeyValueFacts values={event.labels} />
          ) : null}
        </li>
      ))}
    </ol>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  item: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    paddingBottom: theme.spacing(1),
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    '&:last-of-type': { borderBottom: 'none', paddingBottom: 0 },
  }),
  head: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  time: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  rule: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, overflowWrap: 'anywhere', marginLeft: 'auto' }),
  transition: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  arrow: css({ color: theme.colors.text.secondary }),
  value: css({ marginLeft: 'auto', color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  reason: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});

