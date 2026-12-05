import { css } from '@emotion/css';
import {
  Button,
  Card,
  ConfirmModal,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useState } from 'react';
import { useCancelUpdate, usePushDetail } from '@/hooks/updates';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { PushStatusBadge } from '../components/push-status-badge';

export interface UpdatePushDetailProps {
  pushId: string;
  onBack: () => void;
}

export function UpdatePushDetail({ pushId, onBack }: UpdatePushDetailProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const query = usePushDetail(pushId);
  const cancel = useCancelUpdate();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const detail = query.data;

  if (query.isLoading) return <LoadingPlaceholder text="Loading push…" />;

  if (query.isError || !detail) {
    return (
      <ApiErrorSurface
        title="Could not load this push"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const cancellable = detail.status === 'pending' || detail.status === 'in_progress';

  const confirmCancel = async () => {
    try {
      await cancel.mutateAsync({ pushId });
      notifySuccess('Push cancelled', detail.version);
      setConfirmOpen(false);
      void query.refetch();
    } catch (err) {
      notifyError('Could not cancel the push', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Button variant="secondary" size="sm" onClick={onBack}>
          Back to pushes
        </Button>
        {cancellable ? (
          <Button variant="destructive" size="sm" onClick={() => setConfirmOpen(true)}>
            Cancel push
          </Button>
        ) : null}
      </div>

      <Card heading={`Push ${detail.version}`}>
        <div className={styles.facts}>
          <Fact label="Status" value={<PushStatusBadge status={detail.status} />} />
          <Fact label="Install" value={detail.installType || '—'} />
          <Fact label="Initiated by" value={detail.initiatedBy || '—'} />
          <Fact label="Initiated" value={formatDateTime(detail.initiatedAt)} />
          <Fact
            label="Scheduled"
            value={detail.scheduledAt ? formatDateTime(detail.scheduledAt) : '—'}
          />
          <Fact
            label="Completed"
            value={detail.completedAt ? formatDateTime(detail.completedAt) : '—'}
          />
          <Fact
            label="Cancelled"
            value={detail.cancelledAt ? formatDateTime(detail.cancelledAt) : '—'}
          />
        </div>
      </Card>

      <div className={table.wrapper}>
        <table className={table.table}>
          <thead>
            <tr>
              <th className={table.headCell}>Device</th>
              <th className={table.headCell}>Status</th>
              <th className={table.headCell}>Sent</th>
              <th className={table.headCell}>Acknowledged</th>
              <th className={table.headCell}>Error</th>
            </tr>
          </thead>
          <tbody>
            {(detail.devices ?? []).map((device) => (
              <tr key={device.id ?? device.deviceId}>
                <td className={table.cell}>
                  {device.deviceName || device.deviceId || '—'}
                  <span className={styles.sub}>{device.deviceId}</span>
                </td>
                <td className={table.cell}>
                  <PushStatusBadge status={device.status} />
                </td>
                <td className={table.cell}>{device.sentAt ? formatDateTime(device.sentAt) : '—'}</td>
                <td className={table.cell}>
                  {device.acknowledgedAt ? formatDateTime(device.acknowledgedAt) : '—'}
                </td>
                <td className={table.cell}>{device.error || '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <ConfirmModal
        isOpen={confirmOpen}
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
        onDismiss={() => setConfirmOpen(false)}
      />
    </div>
  );
}

function Fact({ label, value }: { label: string; value: React.ReactNode }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.fact}>
      <span className={styles.factLabel}>{label}</span>
      <span className={styles.factValue}>{value}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  facts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  fact: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  factLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  factValue: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  sub: css({ display: 'block', color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
