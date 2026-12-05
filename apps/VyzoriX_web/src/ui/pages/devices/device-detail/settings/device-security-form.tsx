import { useState } from 'react';
import { Switch, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { css } from '@emotion/css';
import type { DeviceSettingsResult } from '@/hooks/device';
import { useUpdateDeviceSettings } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { DeviceCard } from '../overview/device-card';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';

export interface DeviceSecurityFormProps {
  imei: string;
  settings?: DeviceSettingsResult;
}

export function DeviceSecurityForm({ imei, settings }: DeviceSecurityFormProps) {
  const styles = useStyles2(getStyles);
  const update = useUpdateDeviceSettings();
  const [error, setError] = useState<string | null>(null);
  const enabled = settings?.enforceHmac === true;

  const toggle = async (next: boolean) => {
    setError(null);
    try {
      await update.mutateAsync({
        imei,
        data: { enforceHmac: next },
      });
      notifySuccess(next ? 'Signed commands required' : 'Signed commands optional');
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not update command signing', message);
    }
  };

  return (
    <DeviceCard title="Security">
      <div className={styles.row}>
        <div>
          <span className={styles.label}>Require HMAC-signed commands</span>
          <span className={styles.description}>
            Every command is signed by the server. When this is on, a device without a
            registered signing key is refused instead of receiving an unverifiable command.
          </span>
        </div>
        <DeviceSurfaceAction surface="settings" level="write">
          <Switch checked={enabled} disabled={update.isPending} onChange={(event) => void toggle(event.target.checked)} />
        </DeviceSurfaceAction>
      </div>
      {error ? <p role="alert" className={styles.error}>{error}</p> : null}
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'flex',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: theme.spacing(2),
  }),
  label: css({ display: 'block', color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  description: css({
    display: 'block',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    overflowWrap: 'anywhere',
  }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
