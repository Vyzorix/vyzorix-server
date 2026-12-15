import { css } from '@emotion/css';
import { useState } from 'react';
import {
  Button,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Tag,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useAuthStore } from '@/stores';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  useApproveAuditExport,
  useAuditChainVerify,
  useAuditExportRequests,
  useRequestAuditExport,
} from '@/hooks/organization/use-audit-controls';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { PolicyLoadError } from './policy-surfaces';
import { AuditApprovalsSection } from './audit-approvals-section';
import { AuditAnomaliesSection } from './audit-anomalies-section';

function formatWhen(value: number | undefined): string {
  if (!value) return '—';
  return new Date(value).toLocaleString();
}

export function AuditPolicyTab() {
  const styles = useStyles2(getStyles);
  const { can, isLoading: capsLoading } = useCapabilities();
  const currentUserId = useAuthStore((state) => state.user?.id);
  const verify = useAuditChainVerify();
  const exports = useAuditExportRequests();
  const requestExport = useRequestAuditExport();
  const approve = useApproveAuditExport();
  const [reason, setReason] = useState('');

  const isAdmin = !capsLoading && can('audit.read');
  const onVerify = async () => {
    try {
      const result = await verify.verify();
      const data = result.data;
      if (data?.ok) {
        notifySuccess('Audit chain verified', `${data.checked ?? 0} entries match their hashes.`);
      } else {
        notifyError(
          'The audit chain does not verify',
          data?.broken_at ? `The first broken entry is ${data.broken_at}.` : 'No entry matched.',
        );
      }
    } catch (error) {
      notifyError('Could not verify the audit chain', describeError(error));
    }
  };

  const onRequest = async () => {
    try {
      const result = await requestExport.request(reason.trim());
      setReason('');
      notifySuccess(
        'Export requested',
        `A different administrator must approve request ${result?.id ?? ''} before the export runs.`,
      );
    } catch (error) {
      notifyError('Could not request the export', describeError(error));
    }
  };

  const onApprove = async (requestId: string | undefined) => {
    if (!requestId) return;
    try {
      await approve.approve(requestId);
      notifySuccess('Export approved', 'The requester can now run the export once.');
    } catch (error) {
      notifyError('Could not approve the export', describeError(error));
    }
  };

  return (
    <div className={styles.stack}>
      <InfoBox title="Audit trail">
        Every administrative action is written to a per-organisation hash chain. Verifying it
        recomputes the chain and reports the first entry that no longer matches.
      </InfoBox>

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Tamper evidence</h3>
        <div className={styles.actions}>
          <Button variant="secondary" onClick={() => void onVerify()} loading={verify.isVerifying}>
            Verify the audit chain
          </Button>
          {verify.result ? (
            <Tag
              name={
                verify.result.ok
                  ? `Verified ${verify.result.checked ?? 0} entries`
                  : `Broken at ${verify.result.broken_at ?? 'an entry'}`
              }
              colorIndex={verify.result.ok ? 2 : 5}
            />
          ) : null}
        </div>
        {verify.error ? (
          <Text variant="sm" color="error">
            {describeError(verify.error)}
          </Text>
        ) : null}
      </section>

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Bulk export approvals</h3>
        <Text variant="sm" color="secondary">
          When the organisation requires approval, a bulk audit export needs a second
          administrator. One approval authorises one export.
        </Text>
        <div className={styles.actions}>
          <Input
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder="Why this export is needed"
            aria-label="Export reason"
            className={styles.reason}
          />
          <Button
            variant="secondary"
            onClick={() => void onRequest()}
            loading={requestExport.isRequesting}
            disabled={requestExport.isRequesting}
          >
            Request an export
          </Button>
        </div>

        {exports.isLoading ? (
          <LoadingPlaceholder text="Loading export requests…" />
        ) : exports.isError ? (
          <PolicyLoadError
            subject="export requests"
            error={exports.error}
            onRetry={() => void exports.refetch()}
          />
        ) : exports.requests.length === 0 ? (
          <Text variant="sm" color="secondary">
            No export requests have been made.
          </Text>
        ) : (
          <div className={styles.rows}>
            {exports.requests.map((request) => {
              const ownRequest = Boolean(currentUserId) && request.requested_by === currentUserId;
              return (
                <div key={request.id} className={styles.row}>
                  <div className={styles.info}>
                    <Text weight="medium">{request.status ?? 'pending'}</Text>
                    <Text variant="sm" color="secondary">
                      Requested by {request.requested_by ?? '—'} · {formatWhen(request.created_at)} ·
                      expires {formatWhen(request.expires_at)}
                      {request.reason ? ` · ${request.reason}` : ''}
                    </Text>
                  </div>
                  {request.status === 'pending' ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => void onApprove(request.id)}
                      loading={approve.isApproving}
                      disabled={approve.isApproving || ownRequest || !isAdmin}
                      title={ownRequest ? 'A different administrator must approve your own request' : undefined}
                    >
                      {ownRequest ? 'Awaiting another administrator' : 'Approve'}
                    </Button>
                  ) : null}
                </div>
              );
            })}
          </div>
        )}
      </section>

      <AuditApprovalsSection />
      <AuditAnomaliesSection />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    borderRadius: theme.shape.radius.lg,
  }),
  panelTitle: css({ margin: 0, fontSize: theme.typography.h6.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  actions: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5), flexWrap: 'wrap' }),
  reason: css({ minWidth: 280 }),
  rows: css({ display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5, 0),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    flexWrap: 'wrap',
  }),
  info: css({ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minWidth: 240 }),
});
