import { css } from '@emotion/css';
import { Button, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useState } from 'react';
import { useDevices } from '@/hooks/device';
import { DeviceStatusBadge } from '@/ui/components/device/device-status-badge';

export interface DevicePickerProps {
  selected: Set<string>;
  onToggle: (deviceId: string) => void;
  onSelectMany: (deviceIds: string[]) => void;
  onClear: () => void;
}

export function DevicePicker({ selected, onToggle, onSelectMany, onClear }: DevicePickerProps) {
  const styles = useStyles2(getStyles);
  const [search, setSearch] = useState('');
  const query = useDevices({ limit: 50, search: search.trim() || undefined });
  const devices = query.data?.devices ?? [];
  const ids = devices.map((device) => device.id ?? device.imei ?? '').filter(Boolean);

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <input
          className={styles.search}
          type="search"
          value={search}
          placeholder="Search devices by name, IMEI or model"
          onChange={(event) => setSearch(event.target.value)}
        />
        <span className={styles.count}>{selected.size} selected</span>
      </div>

      <div className={styles.actions}>
        <Button variant="secondary" size="sm" onClick={() => onSelectMany(ids)} disabled={ids.length === 0}>
          Select results
        </Button>
        <Button variant="secondary" size="sm" onClick={onClear} disabled={selected.size === 0}>
          Clear
        </Button>
      </div>

      {query.isLoading ? <LoadingPlaceholder text="Loading devices…" /> : null}
      {!query.isLoading && devices.length === 0 ? (
        <span className={styles.muted}>No devices match this search.</span>
      ) : null}

      <ul className={styles.list}>
        {devices.map((device) => {
          const id = device.id ?? device.imei ?? '';
          if (!id) return null;
          return (
            <li key={id}>
              <label className={styles.row}>
                <input
                  type="checkbox"
                  checked={selected.has(id)}
                  onChange={() => onToggle(id)}
                />
                <span className={styles.copy}>
                  <span className={styles.name}>{device.device_name || id}</span>
                  <span className={styles.meta}>
                    {device.imei || id}
                    {device.model ? ` · ${device.model}` : ''}
                  </span>
                </span>
                {device.tags && device.tags.length > 0 ? (
                  <span className={styles.tags}>
                    {device.tags.slice(0, 2).map((tag) => (
                      <Tag key={tag} name={tag} />
                    ))}
                  </span>
                ) : null}
                <DeviceStatusBadge online={device.online} status={device.status} />
              </label>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  search: css({
    flex: '1 1 220px',
    padding: '8px 10px',
    borderRadius: 6,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
  }),
  count: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5) }),
  list: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    maxHeight: 280,
    overflowY: 'auto',
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: theme.spacing(1),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    cursor: 'pointer',
    '&:first-of-type': { borderTop: 'none' },
  }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: 1, minWidth: 0, marginRight: 'auto' }),
  name: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  meta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  tags: css({ display: 'flex', gap: 4 }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
