import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { DeviceDetailResult } from '@/hooks/device';
import { DeviceStatusBadge } from '@/ui/components/device/device-status-badge';

export interface DeviceDetailHeaderProps {
  imei: string;
  device?: DeviceDetailResult;
}

export function DeviceDetailHeader({ device }: DeviceDetailHeaderProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  return (
    <div className={styles.actions}>
      {device ? <DeviceStatusBadge online={device.status === 'online'} status={device.status} /> : null}
      <Button variant="secondary" size="sm" onClick={() => void navigate({ to: '/app/devices' })}>
        Back to devices
      </Button>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
});
