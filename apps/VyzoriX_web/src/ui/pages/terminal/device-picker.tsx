import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { DeviceSelect } from '@/ui/components/shared/device-selector';
import { EmptySurface } from '@/ui/components/shared/surface-state';

export interface DevicePickerProps {
  onSelect: (imei: string) => void;
}

export function DevicePicker({ onSelect }: DevicePickerProps) {
  const styles = useStyles2(getStyles);
  const organizationId = useCurrentOrganizationId();

  if (!organizationId) {
    return (
      <EmptySurface
        illustration="access"
        title="Choose an organisation first"
        detail="A terminal runs inside an organisation. Pick one, then choose the device to open."
      />
    );
  }

  return (
    <div className={styles.wrap}>
      <EmptySurface
        illustration="browse"
        title="Choose a device to open"
        detail="Search for a device by name or IMEI, then pick it from the list. The shell and its files run in the device container."
      />
      <div className={styles.controls}>
        <DeviceSelect
          value={null}
          onChange={(imei) => {
            if (imei) onSelect(imei);
          }}
          autoFocus
          ariaLabel="Device to open"
        />
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(2),
    paddingBottom: theme.spacing(3),
  }),
  controls: css({ width: '100%', maxWidth: 560 }),
});
