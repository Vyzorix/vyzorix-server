import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared';
import { actionLabel, useActivityLog, type ActivityEntry } from '@/hooks/logs';
import { usePreferencesFormat } from '@/hooks/preferences';
import { HomeEmpty, HomeError, HomeLoading } from './home-empty';
import { HomeRow, HomeRowList, type HomeRowTone } from './home-row';

function resultTone(result: string): HomeRowTone {
  if (result === 'failure') return 'error';
  if (result === 'blocked') return 'warning';

  return 'online';
}

export function RecentActivity() {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const format = usePreferencesFormat();
  const canOrg = !capabilities.isLoading && capabilities.can('audit.read');
  const scope = canOrg ? 'organization' : 'personal';
  const activity = useActivityLog(scope, {});
  const entries: ActivityEntry[] = activity.entries.slice(0, 6);

  return (
    <section className={styles.wrap} aria-label="Recent activity">
      <header className={styles.head}>
        <h2 className={styles.heading}>Recent activity</h2>
        <Link to="/app/logs" className={styles.footerLink}>
          View logs
          <Icon name="arrow-right" size="xs" />
        </Link>
      </header>

      <div className={styles.card}>
        {activity.isLoading ? (
          <HomeLoading text="Loading activity…" />
        ) : activity.isError ? (
          <HomeError title="Could not load activity" onRetry={() => void activity.refetch()} />
        ) : entries.length === 0 ? (
          <HomeEmpty
            topic="terminal-recording"
            title="Nothing has happened yet"
            detail="Sign-ins, device approvals and commands are recorded here."
          />
        ) : (
          <HomeRowList label="Recent activity">
            {entries.map((entry) => (
              <HomeRow
                key={entry.id}
                tone={resultTone(entry.result)}
                title={actionLabel(entry.action)}
                subtitle={[entry.actor, entry.resourceType].filter(Boolean).join(' · ')}
                trailing={format.formatTimestamp(entry.createdAt.getTime())}
              />
            ))}
          </HomeRowList>
        )}
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  head: css({ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: theme.spacing(2) }),
  heading: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  footerLink: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.link,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
});
