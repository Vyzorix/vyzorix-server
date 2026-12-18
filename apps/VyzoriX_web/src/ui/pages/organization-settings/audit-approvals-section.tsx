import { css } from '@emotion/css';
import { useState } from 'react';
import {
  Button,
  Combobox,
  InfoBox,
  Input,
  LoadingPlaceholder,
  Switch,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import {
  useApprovals,
  useApproveApproval,
  useRejectApproval,
  useRequestApproval,
} from '@/hooks/organization/use-approvals';
import { useSensitiveApprovalPolicy } from '@/hooks/organization/use-audit-controls';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

const ACTION_OPTIONS = [
  { value: 'terminal', label: 'Terminal access' },
  { value: 'secrets', label: 'Deploy secrets' },
];

function formatWhen(value: number | undefined): string {
  if (!value) return '—';

  return new Date(value).toLocaleString();
}

export function AuditApprovalsSection() {
  const styles = useStyles2(getStyles);
  const { can } = useCapabilities();
  const policy = useSensitiveApprovalPolicy();
  const approvals = useApprovals('pending');
  const requestApproval = useRequestApproval();
  const approve = useApproveApproval();
  const reject = useRejectApproval();
  const [action, setAction] = useState('terminal');
  const [deviceId, setDeviceId] = useState('');
  const [reason, setReason] = useState('');

  const required = (name: string) => policy.actions.includes(name);
  const toggle = (name: string, on: boolean) => {
    const next = on
      ? [...new Set([...policy.actions, name])]
      : policy.actions.filter((value) => value !== name);
    void policy.save(next).catch((error) => {
      notifyError('Could not save the approval policy', describeError(error));
    });
  };

  const onRequest = async () => {
    try {
      await requestApproval.request(action, deviceId.trim(), reason.trim());
      setReason('');
      notifySuccess('Approval requested', 'A different administrator must approve it before it can be used.');
    } catch (error) {
      notifyError('Could not request the approval', describeError(error));
    }
  };

  const act = async (id: string | undefined, approveIt: boolean) => {
    if (!id) return;
    try {
      if (approveIt) await approve.approve(id);
      else await reject.reject(id);
      notifySuccess(approveIt ? 'Approved' : 'Rejected', 'The requester can see the outcome.');
    } catch (error) {
      notifyError('Could not update the approval', describeError(error));
    }
  };

  return (
    <section className={styles.panel}>
      <h3 className={styles.panelTitle}>Sensitive-action approvals</h3>
      <Text variant="sm" color="secondary">
        When an action is listed here, it needs a second administrator's approval before it runs.
        The approval is consumed by one use on one device.
      </Text>

      <div className={styles.actions}>
        <label className={styles.inline}>
          <Switch
            checked={required('terminal')}
            disabled={policy.isSaving}
            onChange={(event) => toggle('terminal', event.target.checked)}
            aria-label="Require approval for terminal access"
          />
          <span>Terminal access</span>
        </label>
        <label className={styles.inline}>
          <Switch
            checked={required('secrets')}
            disabled={policy.isSaving}
            onChange={(event) => toggle('secrets', event.target.checked)}
            aria-label="Require approval for deploy secrets"
          />
          <span>Deploy secrets</span>
        </label>
      </div>

      <div className={styles.actions}>
        <Combobox
          options={ACTION_OPTIONS}
          value={action}
          onChange={(next) => setAction(next ?? 'terminal')}
          aria-label="Approval action"
        />
        <Input
          value={deviceId}
          onChange={(event) => setDeviceId(event.target.value)}
          placeholder="Device IMEI"
          aria-label="Approval device"
        />
        <Input
          value={reason}
          onChange={(event) => setReason(event.target.value)}
          placeholder="Why this action is needed"
          aria-label="Approval reason"
        />
        <Button
          variant="secondary"
          onClick={() => void onRequest()}
          loading={requestApproval.isRequesting}
          disabled={requestApproval.isRequesting || reason.trim().length < 8 || deviceId.trim() === ''}
        >
          Request approval
        </Button>
      </div>

      {approvals.isLoading ? (
        <LoadingPlaceholder text="Loading approvals…" />
      ) : approvals.approvals.length === 0 ? (
        <Text variant="sm" color="secondary">
          No approvals are waiting.
        </Text>
      ) : (
        <div className={styles.rows}>
          {approvals.approvals.map((entry) => (
            <div key={entry.id} className={styles.row}>
              <div className={styles.info}>
                <Text weight="medium">
                  {entry.action} · {entry.resource_id || 'any device'}
                </Text>
                <Text variant="sm" color="secondary">
                  Requested by {entry.requested_by ?? '—'} · {formatWhen(entry.created_at)} ·
                  expires {formatWhen(entry.expires_at)}
                  {entry.reason ? ` · ${entry.reason}` : ''}
                </Text>
              </div>
              {can('audit.read') ? (
                <div className={styles.rowButtons}>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={approve.isApproving || reject.isRejecting}
                    onClick={() => void act(entry.id, true)}
                  >
                    Approve
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={approve.isApproving || reject.isRejecting}
                    onClick={() => void act(entry.id, false)}
                  >
                    Reject
                  </Button>
                </div>
              ) : null}
            </div>
          ))}
        </div>
      )}

      <InfoBox title="How it is enforced">
        The terminal and deploy-secret routes answer 428 with an approval challenge until a valid
        approval is presented as <code>?approval=&lt;id&gt;</code> or <code>X-Approval-Id</code>.
      </InfoBox>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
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
  inline: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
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
  rowButtons: css({ display: 'flex', gap: theme.spacing(1) }),
});
