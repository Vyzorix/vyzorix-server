import { useStyles2 } from '@vyzorix/ui';
import type { DeviceListItem } from '@/hooks/device';
import { filterTableStyles } from '@/ui/components/shared/table';
import { DeviceRow } from './device-row';

export interface DeviceTableProps {
  devices: DeviceListItem[];
  selected: Set<string>;
  onToggle: (imei: string) => void;
  onToggleAll: () => void;
  selectable?: boolean;
}

export function DeviceTable({
  devices,
  selected,
  onToggle,
  onToggleAll,
  selectable = true,
}: DeviceTableProps) {
  const table = useStyles2(filterTableStyles);

  return (
    <div className={table.wrapper}>
      <table className={table.table}>
        <thead>
          <tr>
            {selectable ? (
              <th className={table.headCell}>
                <input
                  type="checkbox"
                  aria-label="Select all devices"
                  checked={devices.length > 0 && devices.every((device) => selected.has(device.imei ?? device.id ?? ''))}
                  onChange={onToggleAll}
                />
              </th>
            ) : null}
            <th className={table.headCell}>Device</th>
            <th className={table.headCell}>Model</th>
            <th className={table.headCell}>Status</th>
            <th className={table.headCell}>Last seen</th>
            <th className={table.headCell}>Tags</th>
            <th className={table.headCell} />
          </tr>
        </thead>
        <tbody>
          {devices.map((device) => {
            const imei = device.imei ?? device.id ?? '';
            return (
              <DeviceRow
                key={device.id ?? device.imei}
                device={device}
                selected={selected.has(imei)}
                onToggle={onToggle}
                selectable={selectable}
              />
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
