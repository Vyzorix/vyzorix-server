import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  ConfirmModal,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import {
  useAlertRules,
  useDeleteAlertRule,
  useEvaluateAlertRule,
  useUpdateAlertRule,
  type AlertRule,
} from '@/hooks/alerts';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { AlertStateBadge } from '../components/alert-state-badge';
import { AlertSeverityBadge } from '../components/alert-severity-badge';
import {
  ALERT_METRIC_OPTIONS,
  ALERT_STATE_OPTIONS,
  SEVERITY_OPTIONS,
  conditionLabel,
  formatAlertValue,
  metricLabel,
  requestFromRule,
  worstState,
} from '../format';

export interface AlertRulesProps {
  onCreate: () => void;
  onEdit: (rule: AlertRule) => void;
  onDuplicate: (rule: AlertRule) => void;
  onSelect: (ruleId: string) => void;
}

const ENABLED_OPTIONS = [
  { value: 'all', label: 'All rules' },
  { value: 'enabled', label: 'Enabled' },
  { value: 'disabled', label: 'Disabled' },
];

export function AlertRules({ onCreate, onEdit, onDuplicate, onSelect }: AlertRulesProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const rules = useAlertRules();
  const update = useUpdateAlertRule();
  const remove = useDeleteAlertRule();
  const evaluate = useEvaluateAlertRule();
  const [search, setSearch] = useState('');
  const [state, setState] = useState('all');
  const [metric, setMetric] = useState('all');
  const [severity, setSeverity] = useState('all');
  const [enabled, setEnabled] = useState('all');
  const [pendingDelete, setPendingDelete] = useState<AlertRule | null>(null);

  const filtered = useMemo(() => {
    const term = search.trim().toLowerCase();
    return (rules.data?.rules ?? []).filter((rule) => {
      if (term && !(rule.name ?? '').toLowerCase().includes(term)) return false;
      if (metric !== 'all' && rule.metric !== metric) return false;
      if (severity !== 'all' && (rule.severity ?? 'warning') !== severity) return false;
      if (enabled === 'enabled' && !rule.enabled) return false;
      if (enabled === 'disabled' && rule.enabled) return false;
      if (state !== 'all' && worstState(rule) !== state) return false;
      return true;
    });
  }, [rules.data?.rules, search, metric, severity, enabled, state]);

  if (rules.isLoading) return <LoadingPlaceholder text="Loading alert rules…" />;

  if (rules.isError) {
    return (
      <ApiErrorSurface
        title="Could not load alert rules"
        error={rules.error}
        onRetry={() => void rules.refetch()}
      />
    );
  }

  const allRules = rules.data?.rules ?? [];

  const toggleEnabled = async (rule: AlertRule) => {
    try {
      await update.mutateAsync({
        id: rule.id ?? '',
        data: requestFromRule(rule, { enabled: !rule.enabled }),
      });
      notifySuccess(rule.enabled ? 'Rule disabled' : 'Rule enabled', rule.name);
    } catch (err) {
      notifyError('Could not update the rule', describeError(err));
    }
  };

  const doEvaluate = async (rule: AlertRule) => {
    try {
      await evaluate.mutateAsync({ id: rule.id ?? '' });
      notifySuccess('Rule evaluated', rule.name);
    } catch (err) {
      notifyError('Could not evaluate the rule', describeError(err));
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete?.id) return;
    try {
      await remove.mutateAsync({ id: pendingDelete.id });
      notifySuccess('Rule deleted', pendingDelete.name);
      setPendingDelete(null);
    } catch (err) {
      notifyError('Could not delete the rule', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <input
          className={styles.search}
          type="search"
          value={search}
          placeholder="Search rules by name"
          onChange={(event) => setSearch(event.target.value)}
        />
        <Combobox
          options={ALERT_STATE_OPTIONS}
          value={state}
          onChange={(next) => setState(next ?? 'all')}
          aria-label="State"
        />
        <Combobox
          options={[{ value: 'all', label: 'All metrics' }, ...ALERT_METRIC_OPTIONS]}
          value={metric}
          onChange={(next) => setMetric(next ?? 'all')}
          aria-label="Metric"
        />
        <Combobox
          options={[{ value: 'all', label: 'All severities' }, ...SEVERITY_OPTIONS]}
          value={severity}
          onChange={(next) => setSeverity(next ?? 'all')}
          aria-label="Severity"
        />
        <Combobox
          options={ENABLED_OPTIONS}
          value={enabled}
          onChange={(next) => setEnabled(next ?? 'all')}
          aria-label="Enabled"
        />
        <PermissionAction action="alerts.write">
          <Button variant="primary" size="sm" onClick={onCreate}>
            New rule
          </Button>
        </PermissionAction>
      </div>

      {allRules.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="No alert rules yet."
          detail="Create a rule to watch offline devices, offline percentage or command failure rate."
          actions={
            <PermissionAction action="alerts.write">
              <Button variant="primary" size="sm" onClick={onCreate}>
                Create the first rule
              </Button>
            </PermissionAction>
          }
        />
      ) : filtered.length === 0 ? (
        <span className={styles.muted}>No rules match these filters.</span>
      ) : (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>Name</th>
                <th className={table.headCell}>Severity</th>
                <th className={table.headCell}>Condition</th>
                <th className={table.headCell}>For</th>
                <th className={table.headCell}>Repeat</th>
                <th className={table.headCell}>State</th>
                <th className={table.headCell}>Instances</th>
                <th className={table.headCell}>Enabled</th>
                <th className={table.headCell}>Updated</th>
                <th className={table.headCell} />
              </tr>
            </thead>
            <tbody>
              {filtered.map((rule) => (
                <tr key={rule.id}>
                  <td className={table.cell}>
                    <button type="button" className={styles.nameButton} onClick={() => rule.id && onSelect(rule.id)}>
                      {rule.name || rule.id}
                    </button>
                    <span className={styles.subLine}>{metricLabel(rule.metric)}</span>
                  </td>
                  <td className={table.cell}>
                    <AlertSeverityBadge severity={rule.severity} />
                  </td>
                  <td className={table.cell}>
                    {conditionLabel(rule.condition)} {formatAlertValue(rule.threshold)}
                  </td>
                  <td className={table.cell}>{rule.for_seconds ?? 0}s</td>
                  <td className={table.cell}>{rule.notify_interval_seconds ?? 0}s</td>
                  <td className={table.cell}>
                    <AlertStateBadge state={worstState(rule)} />
                  </td>
                  <td className={table.cell}>{(rule.instances ?? []).length}</td>
                  <td className={table.cell}>{rule.enabled ? 'Yes' : 'No'}</td>
                  <td className={table.cell}>
                    {rule.updated_at ? formatDateTime(rule.updated_at) : '—'}
                  </td>
                  <td className={table.cell}>
                    <div className={table.actions}>
                      <Button variant="secondary" size="sm" onClick={() => rule.id && onSelect(rule.id)}>
                        View
                      </Button>
                      <PermissionAction action="alerts.write">
                        <Button variant="secondary" size="sm" onClick={() => onEdit(rule)}>
                          Edit
                        </Button>
                      </PermissionAction>
                      <PermissionAction action="alerts.write">
                        <Button variant="secondary" size="sm" onClick={() => onDuplicate(rule)}>
                          Duplicate
                        </Button>
                      </PermissionAction>
                      <PermissionAction action="alerts.write">
                        <Button variant="secondary" size="sm" onClick={() => void toggleEnabled(rule)}>
                          {rule.enabled ? 'Disable' : 'Enable'}
                        </Button>
                      </PermissionAction>
                      <PermissionAction action="alerts.write">
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => void doEvaluate(rule)}
                        >
                          Evaluate
                        </Button>
                      </PermissionAction>
                      <PermissionAction action="alerts.delete">
                        <Button variant="destructive" size="sm" onClick={() => setPendingDelete(rule)}>
                          Delete
                        </Button>
                      </PermissionAction>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <ConfirmModal
        isOpen={pendingDelete !== null}
        title="Delete this alert rule?"
        destructive
        body={<p style={{ margin: 0 }}>The rule and its instances will be removed. This cannot be undone.</p>}
        confirmText="Delete rule"
        isConfirming={remove.isPending}
        onConfirm={() => void confirmDelete()}
        onDismiss={() => setPendingDelete(null)}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  search: css({
    flex: '1 1 220px',
    padding: '8px 10px',
    borderRadius: 6,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
  }),
  nameButton: css({
    border: 'none',
    background: 'transparent',
    padding: 0,
    cursor: 'pointer',
    color: theme.colors.text.link,
    fontWeight: theme.typography.fontWeightMedium,
    textAlign: 'left',
  }),
  subLine: css({ display: 'block', color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
