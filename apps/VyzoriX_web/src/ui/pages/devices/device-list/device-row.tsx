import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { DeviceListItem } from '@/hooks/device';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { filterTableStyles } from '@/ui/components/shared/table';
import { DeviceStatusBadge } from '@/ui/components/device/device-status-badge';
import { DeviceAvatar } from '@/ui/components/device/device-avatar';
import { formatDateTime } from '@/ui/pages/profile/profile-page';

export interface DeviceRowProps {
  device: DeviceListItem;
  selected?: boolean;
  onToggle?: (imei: string) => void;
  selectable?: boolean;
}

export function DeviceRow({ device, selected = false, onToggle, selectable = true }: DeviceRowProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const navigate = useNavigate();
  const imei = device.imei ?? device.id ?? '';
  const name = device.device_name?.trim() || imei;

  const open = (tab?: string) => {
    if (!imei) return;
    void navigate({
      to: '/app/devices/$imei',
      params: { imei },
      search: tab ? { tab } : undefined,
    } as never);
  };

  return (
    <tr>
      {selectable ? (
        <td className={table.cell}>
          <input
            type="checkbox"
            aria-label={`Select ${name}`}
            checked={selected}
            onChange={() => onToggle?.(imei)}
          />
        </td>
      ) : null}
      <td className={table.cell}>
        <div className={styles.deviceCell}>
          <DeviceAvatar id={imei} size={40} />
          <div>
            <button type="button" className={styles.nameButton} onClick={() => open()}>
              {name}
            </button>
            <span className={styles.subLine}>{imei}</span>
          </div>
        </div>
      </td>
      <td className={table.cell}>
        <span className={styles.primaryText}>{device.model || '—'}</span>
        <span className={styles.subLine}>{device.manufacturer || ''}</span>
      </td>
      <td className={table.cell}>
        <DeviceStatusBadge online={device.online} status={device.status} />
      </td>
      <td className={table.cell}>{formatDateTime(device.last_seen)}</td>
      <td className={table.cell}>
        {device.tags && device.tags.length > 0 ? (
          <span className={styles.tagRow}>
            {device.tags.slice(0, 4).map((tag) => (
              <Tag key={tag} name={tag} />
            ))}
          </span>
        ) : (
          '—'
        )}
      </td>
      <td className={table.cell}>
        <div className={styles.rowActions}>
          <Button variant="secondary" size="sm" onClick={() => open()}>
            Open
          </Button>
          <DeviceSurfaceAction surface="commands" level="write">
            <Button variant="secondary" size="sm" onClick={() => open('commands')}>
              Command
            </Button>
          </DeviceSurfaceAction>
          <DeviceSurfaceAction surface="terminal" level="write">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => void navigate({ to: '/app/terminal', search: { imei } as never })}
            >
              Terminal
            </Button>
          </DeviceSurfaceAction>
        </div>
      </td>
    </tr>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  deviceCell: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  rowActions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  nameButton: css({
    display: 'block',
    padding: 0,
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    cursor: 'pointer',
    textAlign: 'left',
    '&:hover': { textDecoration: 'underline' },
  }),
  primaryText: css({
    display: 'block',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
  }),
  subLine: css({
    display: 'block',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  tagRow: css({ display: 'inline-flex', gap: 4, flexWrap: 'wrap' }),
});
