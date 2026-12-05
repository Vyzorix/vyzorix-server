import { useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, ConfirmModal, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useDeregisteredDevices, useDeregisterDevice, useRestoreDevice } from '@/hooks/device';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { Page } from '@/ui/components/layout';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';

interface DeleteTarget {
  imei: string;
  name: string;
}

export function DeregisteredDevicesPage() {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const navigate = useNavigate();
  const list = useDeregisteredDevices();
  const restore = useRestoreDevice();
  const remove = useDeregisterDevice();
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null);
  const devices = list.data?.devices ?? [];

  const doRestore = async (imei: string) => {
    try {
      await restore.mutateAsync({ imei });
      notifySuccess('Device restored', imei);
      void list.refetch();
    } catch (err) {
      notifyError('Could not restore the device', describeError(err));
    }
  };

  const doDelete = async () => {
    if (!deleteTarget) return;
    try {
      await remove.mutateAsync({ imei: deleteTarget.imei, params: { hard: true } });
      notifySuccess('Device permanently deleted', deleteTarget.name);
      setDeleteTarget(null);
      void list.refetch();
    } catch (err) {
      notifyError('Could not delete the device', describeError(err));
    }
  };

  return (
    <Page
      title="Deregistered devices"
      subTitle="Devices removed from the estate are retained for 30 days, then deleted automatically."
      actions={
        <Button variant="secondary" size="sm" onClick={() => void navigate({ to: '/app/devices' } as never)}>
          Back to devices
        </Button>
      }
    >
      {list.isLoading ? <LoadingPlaceholder text="Loading deregistered devices…" /> : null}
      {list.isError ? (
        <ApiErrorSurface
          title="Could not load deregistered devices"
          error={list.error}
          onRetry={() => void list.refetch()}
        />
      ) : null}

      {!list.isLoading && !list.isError && devices.length === 0 ? (
        <EmptySurface
          illustration="overview"
          title="No deregistered devices"
          detail="Devices you remove from the estate appear here until their retention window ends."
        />
      ) : null}

      {devices.length > 0 ? (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>Device</th>
                <th className={table.headCell}>Model</th>
                <th className={table.headCell}>Deregistered</th>
                <th className={table.headCell}>Deletes on</th>
                <th className={table.headCell}>Actions</th>
              </tr>
            </thead>
            <tbody>
              {devices.map((device) => {
                const imei = device.imei ?? device.id ?? '';
                const name = device.device_name?.trim() || imei || '—';
                return (
                  <tr key={device.id ?? imei}>
                    <td className={table.cell}>
                      <span className={styles.name}>{name}</span>
                      <span className={table.subLine}>{imei}</span>
                    </td>
                    <td className={table.cell}>
                      {[device.manufacturer, device.model].filter(Boolean).join(' ') || '—'}
                    </td>
                    <td className={table.cell}>
                      {device.deregistered_at !== undefined ? formatDateTime(device.deregistered_at) : '—'}
                    </td>
                    <td className={table.cell}>
                      {device.deletion_scheduled_at ? (
                        <Tag name={formatDateTime(device.deletion_scheduled_at) ?? '—'} />
                      ) : (
                        '—'
                      )}
                    </td>
                    <td className={table.cell}>
                      <div className={table.actions}>
                        <PermissionAction action="devices.write" scope="devices:*">
                          <Button
                            variant="secondary"
                            size="sm"
                            loading={restore.isPending}
                            onClick={() => void doRestore(imei)}
                          >
                            Restore
                          </Button>
                        </PermissionAction>
                        <PermissionAction action="devices.delete" scope="devices:*">
                          <Button
                            variant="destructive"
                            size="sm"
                            onClick={() => setDeleteTarget({ imei, name })}
                          >
                            Delete permanently
                          </Button>
                        </PermissionAction>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : null}

      <ConfirmModal
        isOpen={deleteTarget !== null}
        title="Delete this device permanently?"
        destructive
        body={
          <p style={{ margin: 0 }}>
            <strong>{deleteTarget?.name}</strong> and its retained records will be removed. This
            cannot be undone.
          </p>
        }
        confirmText="Delete permanently"
        isConfirming={remove.isPending}
        onConfirm={() => void doDelete()}
        onDismiss={() => setDeleteTarget(null)}
      />
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  name: css({ display: 'block', fontWeight: theme.typography.fontWeightMedium }),
});
