import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  ConfirmModal,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useState } from 'react';
import { useCancelUpdate, useUpdateHistory, type UpdatePush } from '@/hooks/updates';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { PUSH_STATUS_OPTIONS } from '../format';
import { UpdatesPagination } from '../components/updates-pagination';
import { PushStatusBadge } from '../components/push-status-badge';

const PAGE_SIZE = 20;

export function UpdatesPushes({ onSelect }: { onSelect: (pushId: string) => void }) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(1);
  const [pendingCancel, setPendingCancel] = useState<UpdatePush | null>(null);
  const query = useUpdateHistory({
    status: status === 'all' ? undefined : status,
    page,
    limit: PAGE_SIZE,
  });
  const cancel = useCancelUpdate();

  const confirmCancel = async () => {
    if (!pendingCancel) return;
    try {
      await cancel.mutateAsync({ pushId: pendingCancel.id });
      notifySuccess('Push cancelled', pendingCancel.version);
      setPendingCancel(null);
      void query.refetch();
    } catch (err) {
      notifyError('Could not cancel the push', describeError(err));
    }
  };

  if (query.isLoading) return <LoadingPlaceholder text="Loading pushes…" />;

  if (query.isError) {
    return (
      <ApiErrorSurface
        title="Could not load pushes"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const pushes = query.data?.pushes ?? [];
  const pagination = query.data?.pagination;

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Combobox
          options={PUSH_STATUS_OPTIONS}
          value={status}
          onChange={(next) => {
            setStatus(next ?? 'all');
            setPage(1);
          }}
          aria-label="Push status"
        />
        <span className={styles.count}>{pagination?.total ?? pushes.length} pushes</span>
      </div>

      {pushes.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="No pushes yet."
          detail="Push a version to devices from the Versions tab."
        />
      ) : (
        <>
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Version</th>
                  <th className={table.headCell}>Install</th>
                  <th className={table.headCell}>Status</th>
                  <th className={table.headCell}>Devices</th>
                  <th className={table.headCell}>Initiated by</th>
                  <th className={table.headCell}>Initiated</th>
                  <th className={table.headCell} />
                </tr>
              </thead>
              <tbody>
                {pushes.map((push) => {
                  const cancellable = push.status === 'pending' || push.status === 'in_progress';
                  return (
                    <tr key={push.id}>
                      <td className={table.cell}>{push.version}</td>
                      <td className={table.cell}>{push.installType}</td>
                      <td className={table.cell}>
                        <PushStatusBadge status={push.status} />
                      </td>
                      <td className={table.cell}>
                        {push.devices.sent} sent · {push.devices.acknowledged} acked ·{' '}
                        {push.devices.failed} failed · {push.devices.total} total
                      </td>
                      <td className={table.cell}>{push.initiatedBy || '—'}</td>
                      <td className={table.cell}>{formatDateTime(push.initiatedAt.getTime())}</td>
                      <td className={table.cell}>
                        <div className={table.actions}>
                          <Button variant="secondary" size="sm" onClick={() => onSelect(push.id)}>
                            View
                          </Button>
                          {cancellable ? (
                            <Button
                              variant="destructive"
                              size="sm"
                              onClick={() => setPendingCancel(push)}
                            >
                              Cancel
                            </Button>
                          ) : null}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          <UpdatesPagination
            page={pagination?.page ?? page}
            totalPages={pagination?.totalPages ?? 1}
            total={pagination?.total}
            onChange={setPage}
          />
        </>
      )}

      <ConfirmModal
        isOpen={pendingCancel !== null}
        title="Cancel this push?"
        destructive
        body={
          <p style={{ margin: 0 }}>
            Devices that have not started the update will be skipped. This cannot be undone.
          </p>
        }
        confirmText="Cancel push"
        isConfirming={cancel.isPending}
        onConfirm={() => void confirmCancel()}
        onDismiss={() => setPendingCancel(null)}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  count: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
