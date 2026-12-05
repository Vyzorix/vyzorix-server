import { css } from '@emotion/css';
import { Button, Combobox, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import { useDebounce } from '@/hooks/_shared/use-debounce';
import { useDevices } from '@/hooks/device/use-devices';

export interface DeviceFilterPickerProps {
  value?: string;
  onChange: (deviceId?: string) => void;
}

/**
 * Server-backed device picker. The search input drives `GET /devices?search=`
 * so large estates are not limited to a prefetched page; the combobox lists the
 * current results and keeps the selected device visible if it falls outside them.
 */
export function DeviceFilterPicker({ value, onChange }: DeviceFilterPickerProps) {
  const styles = useStyles2(getStyles);
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebounce(search, 300);
  const devices = useDevices({ limit: 50, search: debouncedSearch.trim() || undefined });

  const options = useMemo(() => {
    const next = [{ value: '', label: 'All devices' }];
    for (const device of devices.data?.devices ?? []) {
      if (!device.id) continue;
      next.push({
        value: device.id,
        label: device.device_name || device.imei || device.id,
      });
    }
    if (value && !next.some((option) => option.value === value)) {
      next.push({ value, label: `Selected device (${value})` });
    }
    return next;
  }, [devices.data?.devices, value]);

  return (
    <div className={styles.wrap}>
      <input
        className={styles.search}
        type="search"
        value={search}
        placeholder="Search device name or IMEI"
        aria-label="Search devices"
        onChange={(event) => setSearch(event.target.value)}
      />
      <Combobox
        options={options}
        value={value ?? ''}
        onChange={(next) => onChange(next || undefined)}
        aria-label="Device"
      />
      {value ? (
        <Button variant="secondary" size="sm" onClick={() => onChange(undefined)}>
          Clear
        </Button>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.75), flexWrap: 'wrap' }),
  search: css({
    minWidth: 180,
    padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
});
