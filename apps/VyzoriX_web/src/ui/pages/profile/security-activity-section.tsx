import { css } from '@emotion/css';
import {
  EmptyState,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useSecurityActivity } from '@/hooks/security/use-security-activity';
import { formatDateTime } from './profile-page';

export interface SecurityActivitySectionProps {
  limit?: number;
  showHeading?: boolean;
}

export function SecurityActivitySection({ limit = 15, showHeading = true }: SecurityActivitySectionProps = {}) {
  const styles = useStyles2(getStyles);
  const activity = useSecurityActivity(limit);
  const entries = activity.data?.entries ?? [];

  return (
    <section className={styles.group}>
      {showHeading ? <h3 className={styles.groupTitle}>Recent security activity</h3> : null}

      {activity.isLoading ? <LoadingPlaceholder text="Loading security activity…" /> : null}

      {!activity.isLoading && entries.length === 0 ? (
        <EmptyState icon="shield" message="No security activity yet." />
      ) : null}

      {entries.length > 0 ? (
        <ol className={styles.timeline}>
          {entries.map((entry, index) => (
            <li key={`${entry.created_at}-${entry.action}-${index}`} className={styles.item}>
              <span
                className={entry.result === 'failure' ? styles.dotFailure : styles.dot}
                aria-hidden
              />
              <div className={styles.body}>
                <span className={styles.message}>{entry.message || entry.action}</span>
                <span className={styles.meta}>
                  {formatDateTime(entry.created_at)}
                  {entry.ip_address ? ` · ${entry.ip_address}` : ''}
                </span>
              </div>
            </li>
          ))}
        </ol>
      ) : null}

      <p className={styles.hint}>
        Security events only. Tokens, codes and secrets never appear here.
      </p>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  group: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  groupTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  timeline: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
  }),
  item: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1.5),
  }),
  dot: css({
    width: 8,
    height: 8,
    marginTop: 6,
    borderRadius: '50%',
    background: theme.colors.text.secondary,
    flexShrink: 0,
  }),
  dotFailure: css({
    width: 8,
    height: 8,
    marginTop: 6,
    borderRadius: '50%',
    background: theme.colors.error?.text ?? theme.colors.text.secondary,
    flexShrink: 0,
  }),
  body: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.25) }),
  message: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.primary }),
  meta: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  hint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
