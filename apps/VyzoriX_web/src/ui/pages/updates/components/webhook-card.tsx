import { css } from '@emotion/css';
import { Card, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useWebhookInfo } from '@/hooks/updates';

export function WebhookCard() {
  const styles = useStyles2(getStyles);
  const query = useWebhookInfo();
  const enabled = query.data?.webhook_enabled === true;
  const events = query.data?.supported_events ?? [];

  return (
    <Card heading="GitHub webhook">
      <div className={styles.stack}>
        <div className={styles.row}>
          <span className={styles.label}>Status</span>
          <Tag name={enabled ? 'enabled' : 'not configured'} colorIndex={enabled ? 1 : 2} />
        </div>
        <div className={styles.row}>
          <span className={styles.label}>Events</span>
          <span className={styles.events}>
            {events.length > 0 ? events.map((event) => <Tag key={event} name={event} />) : '—'}
          </span>
        </div>
        <p className={styles.hint}>
          Configure the GitHub release webhook to keep versions and the changelog in sync without
          pressing Sync now.
        </p>
      </div>
    </Card>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  row: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  label: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, minWidth: 60 }),
  events: css({ display: 'flex', gap: 4, flexWrap: 'wrap' }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
