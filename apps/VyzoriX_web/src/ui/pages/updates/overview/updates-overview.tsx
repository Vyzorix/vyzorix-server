import { css } from '@emotion/css';
import { LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useUpdateHistory, useUpdateStatus } from '@/hooks/updates';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { LatestVersionCard } from '../components/latest-version-card';
import { RecentPushesCard } from '../components/recent-pushes-card';
import { SyncStatusCard } from '../components/sync-status-card';
import { WebhookCard } from '../components/webhook-card';

export interface UpdatesOverviewProps {
  onOpenPush: (pushId: string) => void;
  onSync: () => void;
  isSyncing: boolean;
  canSync: boolean;
}

export function UpdatesOverview({ onOpenPush, onSync, isSyncing, canSync }: UpdatesOverviewProps) {
  const styles = useStyles2(getStyles);
  const status = useUpdateStatus();
  const history = useUpdateHistory({ limit: 5 });

  if (status.isLoading) return <LoadingPlaceholder text="Loading update status…" />;

  if (status.isError) {
    return (
      <ApiErrorSurface
        title="Could not load update status"
        error={status.error}
        onRetry={() => void status.refetch()}
      />
    );
  }

  return (
    <div className={styles.grid}>
      <LatestVersionCard latest={status.data?.latest} />
      <SyncStatusCard
        sync={status.data?.sync}
        onSync={onSync}
        isSyncing={isSyncing}
        canSync={canSync}
      />
      <WebhookCard />
      <div className={styles.wide}>
        <RecentPushesCard pushes={history.data?.pushes} onSelect={onOpenPush} />
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
  }),
  wide: css({ gridColumn: '1 / -1' }),
});
