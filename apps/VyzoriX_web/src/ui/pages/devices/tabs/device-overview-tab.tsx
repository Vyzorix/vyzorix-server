import { css } from '@emotion/css';
import { InfoBox, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useDeviceOverview } from '@/hooks/device';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { DeviceActivityCard } from '../device-detail/overview/device-activity-card';
import { DeviceConnectionCard } from '../device-detail/overview/device-connection-card';
import { DeviceHealthCard } from '../device-detail/overview/device-health-card';
import { DeviceIdentityCard } from '../device-detail/overview/device-identity-card';
import { DeviceLocationCard } from '../device-detail/overview/device-location-card';
import { DeviceOverviewActions } from '../device-detail/overview/device-overview-actions';
import { DeviceTagsCard } from '../device-detail/overview/device-tags-card';
import type { DeviceDetailTab } from '../device-detail/types';

export interface DeviceOverviewTabProps {
  imei: string;
  onTabChange: (tab: DeviceDetailTab) => void;
  isOwner?: boolean;
}

export function DeviceOverviewTab({ imei, onTabChange, isOwner = false }: DeviceOverviewTabProps) {
  const styles = useStyles2(getStyles);
  const overview = useDeviceOverview(imei);
  const data = overview.data;

  if (overview.isLoading && !data) {
    return <LoadingPlaceholder text="Loading device overview…" />;
  }

  if (overview.isError) {
    return (
      <ApiErrorSurface
        title="Could not load the device overview"
        error={overview.error}
        onRetry={() => void overview.refetch()}
      />
    );
  }

  const partial = data?.telemetry === undefined;

  return (
    <div className={styles.stack}>
      {partial ? (
        <InfoBox title="Partial view">
          Some sections are hidden because your role does not include them for this device.
        </InfoBox>
      ) : null}
      <DeviceOverviewActions imei={imei} onTabChange={onTabChange} isOwner={isOwner} />
      <div className={styles.grid}>
        <DeviceIdentityCard device={data?.device} />
        <DeviceConnectionCard status={data?.status} connection={data?.connection} />
        {data?.telemetry ? (
          <>
            <DeviceHealthCard telemetry={data.telemetry} stats={data.metrics} />
            <DeviceLocationCard telemetry={data.telemetry} />
          </>
        ) : null}
        <DeviceTagsCard tags={data?.tags} />
      </div>
      {data?.recent_events !== undefined ? <DeviceActivityCard events={data.recent_events} /> : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
  }),
});
