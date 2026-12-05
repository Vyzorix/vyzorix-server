import { css } from '@emotion/css';
import { Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { UpdatePush } from '@/hooks/updates';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { PushStatusBadge } from './push-status-badge';

export interface RecentPushesCardProps {
  pushes?: UpdatePush[];
  onSelect: (pushId: string) => void;
}

export function RecentPushesCard({ pushes, onSelect }: RecentPushesCardProps) {
  const styles = useStyles2(getStyles);
  const rows = pushes ?? [];

  return (
    <Card heading="Recent pushes">
      {rows.length === 0 ? (
        <span className={styles.muted}>No pushes yet.</span>
      ) : (
        <ul className={styles.list}>
          {rows.map((push) => (
            <li key={push.id}>
              <button type="button" className={styles.row} onClick={() => onSelect(push.id)}>
                <span className={styles.version}>{push.version}</span>
                <PushStatusBadge status={push.status} />
                <span className={styles.meta}>
                  {push.devices.total} device{push.devices.total === 1 ? '' : 's'} ·{' '}
                  {formatDateTime(push.initiatedAt.getTime())}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'grid',
    gridTemplateColumns: 'auto auto 1fr',
    alignItems: 'center',
    gap: theme.spacing(1),
    width: '100%',
    padding: `${theme.spacing(1)} 0`,
    border: 'none',
    borderTop: `1px solid ${theme.colors.border.weak}`,
    background: 'transparent',
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    '&:first-of-type': { borderTop: 'none' },
    '&:hover': { color: theme.colors.text.link },
  }),
  version: css({ fontWeight: theme.typography.fontWeightMedium }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, justifySelf: 'end' }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
