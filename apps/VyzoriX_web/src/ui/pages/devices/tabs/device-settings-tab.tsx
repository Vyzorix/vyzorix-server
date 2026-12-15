import { css } from '@emotion/css';
import { InfoBox, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useDeviceSettings, useDeviceTags, useDeviceThresholds } from '@/hooks/device';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { DeviceIdentityForm } from '../device-detail/settings/device-identity-form';
import { DevicePrivacyForm } from '../device-detail/settings/device-privacy-form';
import { DeviceThresholdsForm } from '../device-detail/settings/device-thresholds-form';
import { DeviceTagsEditor } from '../device-detail/settings/device-tags-editor';
import { DeviceSecurityForm } from '../device-detail/settings/device-security-form';
import { DeviceDangerZone } from '../device-detail/settings/device-danger-zone';

export interface DeviceSettingsTabProps {
  imei: string;
  onDeregistered: () => void;
  online?: boolean;
}

export function DeviceSettingsTab({ imei, onDeregistered, online }: DeviceSettingsTabProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const canWrite = capabilities.canSurface('settings', 'write');
  const settings = useDeviceSettings(imei);
  const thresholds = useDeviceThresholds(imei);
  const tags = useDeviceTags(imei);

  if (settings.isLoading && !settings.data) {
    return <LoadingPlaceholder text="Loading device settings…" />;
  }

  if (settings.isError) {
    return (
      <ApiErrorSurface
        title="Could not load device settings"
        error={settings.error}
        onRetry={() => void settings.refetch()}
      />
    );
  }

  return (
    <div className={styles.stack}>
      {!capabilities.isLoading && !canWrite ? (
        <InfoBox title="Read only">
          You can see this device's settings, but your role cannot change them. Ask an
          organisation administrator if you need edit access.
        </InfoBox>
      ) : null}
      <DeviceIdentityForm imei={imei} settings={settings.data} />
      <DevicePrivacyForm imei={imei} />
      <DeviceThresholdsForm imei={imei} thresholds={thresholds.data?.thresholds} />
      <DeviceSecurityForm imei={imei} settings={settings.data} />
      <DeviceTagsEditor imei={imei} tags={tags.data?.tags} />
      <DeviceDangerZone imei={imei} onDeregistered={onDeregistered} connected={online === true} />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
});
