import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  Input,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import { useDebounce } from '@/hooks/_shared/use-debounce';
import { useDevices } from '@/hooks/device';
import { StatusSurface } from '@/ui/components/shared/surface-state';

export interface DeviceSelectProps {
  value: string | null;
  onChange: (imei: string | null) => void;
  ariaLabel?: string;
  placeholder?: string;
  autoFocus?: boolean;

  showSearch?: boolean;
}

export function DeviceSelect({
  value,
  onChange,
  ariaLabel = 'Device',
  placeholder = 'Select a device…',
  autoFocus,
  showSearch = true,
}: DeviceSelectProps) {
  const styles = useStyles2(getStyles);
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebounce(search, 300);
  const query = useDevices({
    limit: 50,
    search: debouncedSearch.trim() || undefined,
    sort: 'last_seen',
    order: 'desc',
  });

  const options = useMemo<ComboboxOption<string>[]>(() => {
    const next = (query.data?.devices ?? []).flatMap((device) => {
      const imei = device.imei ?? device.id;
      if (!imei) return [];
      const online = device.online === true;
      return [
        {
          value: imei,
          label: device.device_name || device.model || imei,
          description: `${imei} · ${online ? 'online' : device.status ?? 'offline'}`,
        },
      ];
    });

    if (value && !next.some((option) => option.value === value)) {
      next.unshift({ value, label: `Selected device (${value})`, description: value });
    }
    return next;
  }, [query.data?.devices, value]);

  return (
    <div className={styles.wrap}>
      <div className={showSearch ? styles.controls : styles.single}>
        {showSearch ? (
          <Input
            type="search"
            value={search}
            autoFocus={autoFocus}
            placeholder="Search devices by name, IMEI or model"
            aria-label="Search devices"
            onChange={(event) => setSearch(event.target.value)}
          />
        ) : null}
        <Combobox
          options={options}
          value={value}
          onChange={onChange}
          placeholder={placeholder}
          aria-label={ariaLabel}
          isClearable
        />
      </div>

      {showSearch && query.isLoading ? <span className={styles.hint}>Loading devices…</span> : null}
      {showSearch && !query.isLoading && !query.isError && options.length === 0 ? (
        <span className={styles.hint}>No devices match this search.</span>
      ) : null}
      {query.isError ? (
        <StatusSurface
          icon="alert-triangle"
          tone="error"
          title="Could not load devices"
          detail="The device list did not load. Check the connection and try again."
          actions={
            <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void query.refetch()}>
              Try again
            </Button>
          }
        />
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  controls: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr)',
    gap: theme.spacing(1),
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr' },
  }),
  single: css({ display: 'block', minWidth: 240 }),
  hint: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
});
