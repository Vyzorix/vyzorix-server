import { useMemo, useState } from 'react';
import { Button, LoadingPlaceholder } from '@vyzorix/ui';
import { useNavigate } from '@tanstack/react-router';
import { useDashboardStats } from '@/hooks/metrics/use-metrics';
import { useDevices, type DeviceParams } from '@/hooks/device';
import { Page } from '@/ui/components/layout';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { DeviceFilters } from './device-list/device-filters';
import { DeviceListEmpty } from './device-list/device-list-empty';
import { DevicePagination } from './device-list/device-pagination';
import { DeviceStatsRow } from './device-list/device-stats-row';
import { DeviceBulkBar } from './device-list/device-bulk-bar';
import { DeviceTable } from './device-list/device-table';
import {
  DEVICE_PAGE_SIZE,
  type DeviceListPageProps,
  type DeviceListSearch,
} from './device-list/types';

export type { DeviceListPageProps, DeviceListSearch } from './device-list/types';

export function DeviceListPage({ search, onSearchChange }: DeviceListPageProps) {
  const navigate = useNavigate();
  const stats = useDashboardStats();
  const params = useMemo<DeviceParams>(
    () => ({
      page: Math.max(1, Number(search.page) || 1),
      limit: DEVICE_PAGE_SIZE,
      search: search.q,
      status: search.status === 'all' ? undefined : search.status,
      tag: search.tag,
      sort: search.sort ?? 'last_seen',
      order: search.order ?? 'desc',
    }),
    [search.page, search.q, search.status, search.tag, search.sort, search.order],
  );

  const capabilities = useCapabilities();
  const canBulk = capabilities.canSurface('commands', 'write');
  const devices = useDevices(params);
  const rows = devices.data?.devices ?? [];
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const imeis = rows.map((row) => row.imei ?? row.id ?? '').filter(Boolean);
  const toggle = (imei: string) =>
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(imei)) next.delete(imei);
      else next.add(imei);
      return next;
    });
  const toggleAll = () =>
    setSelected((current) =>
      current.size === imeis.length ? new Set() : new Set(imeis),
    );
  const total = devices.data?.total ?? 0;
  const page = Math.max(1, Number(search.page) || 1);
  const filtered = Boolean(search.q || search.tag || (search.status && search.status !== 'all'));

  const update = (patch: Partial<DeviceListSearch>) =>
    onSearchChange({ ...search, ...patch, page: patch.page ?? '1' });

  return (
    <Page
      title="Devices"
      subTitle="Your estate, one card per device"
      actions={
        <PermissionAction action="devices.read" scope="devices:*">
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/app/devices/deregistered' } as never)}
          >
            Deregistered devices
          </Button>
        </PermissionAction>
      }
    >
      <DeviceStatsRow stats={stats.data} />

      <DeviceFilters search={search} onSearchChange={onSearchChange} />

      {devices.isLoading ? <LoadingPlaceholder text="Loading devices…" /> : null}

      {devices.isError ? (
        <ApiErrorSurface
          title="Could not load devices"
          error={devices.error}
          onRetry={() => void devices.refetch()}
        />
      ) : null}

      {!devices.isLoading && !devices.isError && rows.length === 0 ? (
        <DeviceListEmpty
          filtered={filtered}
          onClearFilters={() =>
            onSearchChange({ page: '1', sort: search.sort, order: search.order })
          }
        />
      ) : null}

      {rows.length > 0 ? (
        <>
          {canBulk && selected.size > 0 ? (
            <DeviceBulkBar selected={[...selected]} onClear={() => setSelected(new Set())} />
          ) : null}
          <DeviceTable
            devices={rows}
            selected={selected}
            onToggle={toggle}
            onToggleAll={toggleAll}
            selectable={canBulk}
          />
          <DevicePagination
            page={page}
            pageSize={DEVICE_PAGE_SIZE}
            total={total}
            onPageChange={(next) => update({ page: String(next) })}
          />
        </>
      ) : null}
    </Page>
  );
}
