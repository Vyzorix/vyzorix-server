import { css } from '@emotion/css';
import {
  Button,
  Card,
  ConfirmModal,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useState, type ReactNode } from 'react';
import {
  useAlertHistory,
  useAlertRule,
  useDeleteAlertRule,
  useEvaluateAlertRule,
  useUpdateAlertRule,
  type AlertRule,
} from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { AlertHistoryTimeline } from '../components/alert-history-timeline';
import { AlertInstanceTable } from '../components/alert-instance-table';
import { AlertStateBadge } from '../components/alert-state-badge';
import { AlertSeverityBadge } from '../components/alert-severity-badge';
import { KeyValueFacts } from '../components/key-value-facts';
import { SilenceDialog } from '../components/silence-dialog';
import {
  conditionLabel,
  formatAlertValue,
  groupByLabel,
  metricLabel,
  policyLabel,
  requestFromRule,
  worstState,
} from '../format';

export interface AlertRuleDetailProps {
  ruleId: string;
  onBack: () => void;
  onEdit: (rule: AlertRule) => void;
}

export function AlertRuleDetail({ ruleId, onBack, onEdit }: AlertRuleDetailProps) {
  const styles = useStyles2(getStyles);
  const query = useAlertRule(ruleId);
  const [historyOffset, setHistoryOffset] = useState(0);
  const history = useAlertHistory(ruleId, 50, historyOffset);
  const update = useUpdateAlertRule();
  const remove = useDeleteAlertRule();
  const evaluate = useEvaluateAlertRule();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [silenceOpen, setSilenceOpen] = useState(false);

  if (query.isLoading) return <LoadingPlaceholder text="Loading rule…" />;

  if (query.isError || !query.data) {
    return (
      <ApiErrorSurface
        title="Could not load this rule"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const rule = query.data;

  const doEvaluate = async () => {
    try {
      await evaluate.mutateAsync({ id: ruleId });
      notifySuccess('Rule evaluated', rule.name);
      void query.refetch();
    } catch (err) {
      notifyError('Could not evaluate the rule', describeError(err));
    }
  };

  const toggleEnabled = async () => {
    try {
      await update.mutateAsync({
        id: rule.id ?? '',
        data: requestFromRule(rule, { enabled: !rule.enabled }),
      });
      notifySuccess(rule.enabled ? 'Rule disabled' : 'Rule enabled', rule.name);
      void query.refetch();
    } catch (err) {
      notifyError('Could not update the rule', describeError(err));
    }
  };

  const confirmDelete = async () => {
    try {
      await remove.mutateAsync({ id: ruleId });
      notifySuccess('Rule deleted', rule.name);
      setConfirmOpen(false);
      onBack();
    } catch (err) {
      notifyError('Could not delete the rule', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Button variant="secondary" size="sm" onClick={onBack}>
          Back to rules
        </Button>
        <AlertStateBadge state={worstState(rule)} />
        <AlertSeverityBadge severity={rule.severity} />
        <div className={styles.actions}>
          <PermissionAction action="alerts.write">
            <Button variant="secondary" size="sm" onClick={() => onEdit(rule)}>
              Edit
            </Button>
          </PermissionAction>
          <PermissionAction action="alerts.write">
            <Button
              variant="secondary"
              size="sm"
              loading={evaluate.isPending}
              onClick={() => void doEvaluate()}
            >
              Evaluate
            </Button>
          </PermissionAction>
          <PermissionAction action="alerts.write">
            <Button variant="secondary" size="sm" onClick={() => setSilenceOpen(true)}>
              Silence
            </Button>
          </PermissionAction>
          <PermissionAction action="alerts.write">
            <Button variant="secondary" size="sm" onClick={() => void toggleEnabled()}>
              {rule.enabled ? 'Disable' : 'Enable'}
            </Button>
          </PermissionAction>
          <PermissionAction action="alerts.delete">
            <Button variant="destructive" size="sm" onClick={() => setConfirmOpen(true)}>
              Delete
            </Button>
          </PermissionAction>
        </div>
      </div>

      <Card heading="Definition">
        <div className={styles.facts}>
          <Fact label="Name" value={rule.name || '—'} />
          <Fact label="Kind" value={rule.kind === 'slo' ? 'SLO burn rate' : 'Threshold'} />
          <Fact label="Severity" value={<AlertSeverityBadge severity={rule.severity} />} />
          <Fact label="Metric" value={metricLabel(rule.metric)} />
          {rule.kind === 'slo' ? (
            <>
              <Fact label="SLO target" value={`${rule.slo_target ?? 0}%`} />
              <Fact label="SLO window" value={`${rule.slo_window_seconds ?? 0}s`} />
              <Fact label="Short burn window" value={`${rule.slo_short_window_seconds ?? 0}s`} />
              <Fact label="Long burn window" value={`${rule.slo_long_window_seconds ?? 0}s`} />
            </>
          ) : (
            <Fact label="Group by" value={groupByLabel(rule.group_by)} />
          )}
          <Fact
            label={rule.kind === 'slo' ? 'Burn-rate condition' : 'Condition'}
            value={`${conditionLabel(rule.condition)} ${formatAlertValue(rule.threshold)}`}
          />
          <Fact label="Pending" value={`${rule.for_seconds ?? 0}s`} />
          <Fact label="Repeat interval" value={`${rule.notify_interval_seconds ?? 0}s`} />
          <Fact label="On no data" value={policyLabel(rule.on_no_data)} />
          <Fact label="On error" value={policyLabel(rule.on_error)} />
          <Fact label="Enabled" value={rule.enabled ? 'Yes' : 'No'} />
          <Fact label="Webhook" value={rule.webhook_url || '—'} />
          <Fact label="Labels" value={<KeyValueFacts values={rule.labels} empty="No labels" />} />
          <Fact
            label="Annotations"
            value={<KeyValueFacts values={rule.annotations} empty="No annotations" />}
          />
          <Fact label="Created" value={rule.created_at ? formatDateTime(rule.created_at) : '—'} />
          <Fact label="Updated" value={rule.updated_at ? formatDateTime(rule.updated_at) : '—'} />
        </div>
      </Card>

      <Card heading="Instances">
        <AlertInstanceTable instances={rule.instances ?? []} />
      </Card>

      <Card heading="History">
        {history.isLoading ? (
          <LoadingPlaceholder text="Loading history…" />
        ) : (
          <>
            <AlertHistoryTimeline events={history.data?.events ?? []} />
            <div className={styles.historyPager}>
              <span className={styles.factLabel}>
                {history.data?.total ?? 0} transitions
              </span>
              <Button
                variant="secondary"
                size="sm"
                disabled={historyOffset === 0}
                onClick={() => setHistoryOffset(Math.max(0, historyOffset - 50))}
              >
                Previous
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={!history.data?.has_more}
                onClick={() => setHistoryOffset(historyOffset + 50)}
              >
                Next
              </Button>
            </div>
          </>
        )}
      </Card>

      <SilenceDialog
        isOpen={silenceOpen}
        target={rule.id ? { kind: 'rule', id: rule.id, label: rule.name || rule.id } : null}
        onClose={() => setSilenceOpen(false)}
        onSilenced={() => void query.refetch()}
      />

      <ConfirmModal
        isOpen={confirmOpen}
        title="Delete this alert rule?"
        destructive
        body={<p style={{ margin: 0 }}>The rule and its instances will be removed. This cannot be undone.</p>}
        confirmText="Delete rule"
        isConfirming={remove.isPending}
        onConfirm={() => void confirmDelete()}
        onDismiss={() => setConfirmOpen(false)}
      />
    </div>
  );
}

function Fact({ label, value }: { label: string; value: ReactNode }) {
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
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), marginLeft: 'auto', flexWrap: 'wrap' }),
  facts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  fact: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  factLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  factValue: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize, overflowWrap: 'anywhere' }),
  historyPager: css({ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
});
