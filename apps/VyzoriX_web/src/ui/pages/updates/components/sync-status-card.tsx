import { css } from '@emotion/css';
import { Button, Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { SyncState } from '@/hooks/updates';
import { formatDateTime } from '@/ui/pages/profile/profile-page';

export interface SyncStatusCardProps {
  sync?: SyncState;
  onSync: () => void;
  isSyncing: boolean;
  canSync: boolean;
}

export function SyncStatusCard({ sync, onSync, isSyncing, canSync }: SyncStatusCardProps) {
  const styles = useStyles2(getStyles);
  const status = sync?.status ?? 'idle';

  return (
    <Card heading="Sync">
      <div className={styles.stack}>
        <div className={styles.statusRow}>
          <span className={styles.dot} data-status={status} />
          <span className={styles.status}>{status.replaceAll('_', ' ')}</span>
          {canSync ? (
            <Button variant="secondary" size="sm" loading={isSyncing} onClick={onSync}>
              Sync now
            </Button>
          ) : null}
        </div>
        <div className={styles.grid}>
          <Fact label="Last sync" value={sync?.lastSyncAt ? formatDateTime(sync.lastSyncAt.getTime()) : '—'} />
          <Fact label="Next sync" value={sync?.nextSyncAt ? formatDateTime(sync.nextSyncAt.getTime()) : '—'} />
          <Fact label="Versions found" value={sync?.versionsFound === undefined ? '—' : String(sync.versionsFound)} />
        </div>
        {sync?.error ? <p className={styles.error}>{sync.error}</p> : null}
      </div>
    </Card>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.fact}>
      <span className={styles.factLabel}>{label}</span>
      <span className={styles.factValue}>{value}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  statusRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  dot: css({
    width: 8,
    height: 8,
    borderRadius: '50%',
    background: theme.colors.text.secondary,
    '&[data-status="synced"]': { background: theme.colors.success.text },
    '&[data-status="syncing"]': { background: theme.colors.warning.text },
    '&[data-status="error"]': { background: theme.colors.error.text },
  }),
  status: css({
    textTransform: 'capitalize',
    color: theme.colors.text.primary,
    fontSize: theme.typography.base.fontSize,
    marginRight: 'auto',
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(130px, 1fr))',
    gap: theme.spacing(1),
  }),
  fact: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  factLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  factValue: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
