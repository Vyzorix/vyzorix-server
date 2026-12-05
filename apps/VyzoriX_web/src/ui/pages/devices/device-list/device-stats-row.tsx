import { css } from '@emotion/css';
import { useStyles2 } from '@vyzorix/ui';
import type { DashboardStats } from '@/hooks/device';
import { DeviceStat } from './device-stat';

export interface DeviceStatsRowProps {
  stats?: DashboardStats;
}

export function DeviceStatsRow({ stats }: DeviceStatsRowProps) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.row}>
      <DeviceStat label="Total devices" value={stats?.total_devices ?? 0} />
      <DeviceStat label="Online" value={stats?.online_devices ?? 0} />
      <DeviceStat label="Offline" value={stats?.offline_devices ?? 0} />
      <DeviceStat label="Pending" value={stats?.pending_devices ?? 0} />
    </div>
  );
}

const getStyles = () => ({
  row: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: 12,
    marginBottom: 16,
  }),
});
