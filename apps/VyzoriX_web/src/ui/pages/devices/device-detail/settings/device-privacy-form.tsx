import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import { Card, Switch, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useDevice, useSetDevicePersonal } from '@/hooks/device';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

export function DevicePrivacyForm({ imei }: { imei: string }) {
  const styles = useStyles2(getStyles);
  const device = useDevice(imei);
  const { setPersonal, isSaving } = useSetDevicePersonal(imei);
  const [personal, setPersonalState] = useState(false);

  useEffect(() => {
    setPersonalState(Boolean(device.data?.personal));
  }, [device.data?.personal]);

  if (!device.data?.is_owner) return null;

  const update = async (next: boolean) => {
    setPersonalState(next);
    try {
      await setPersonal(next);
      notifySuccess(
        'Device privacy updated',
        next
          ? 'Only you and administrators can see this device.'
          : 'This device is visible to the organisation again.',
      );
    } catch (error) {
      setPersonalState(!next);
      notifyError('Could not update device privacy', describeError(error));
    }
  };

  return (
    <Card heading="Privacy">
      <div className={styles.row}>
        <div className={styles.text}>
          <Text weight="medium">Personal device</Text>
          <Text variant="sm" color="secondary">
            Hide this device&apos;s status and telemetry from other members. You and administrators
            still see it.
          </Text>
        </div>
        <Switch
          checked={personal}
          disabled={isSaving}
          onChange={(event) => void update(event.target.checked)}
          aria-label="Personal device"
        />
      </div>
    </Card>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  text: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 220 }),
});
