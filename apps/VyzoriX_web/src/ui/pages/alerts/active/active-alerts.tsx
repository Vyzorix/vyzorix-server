import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  LoadingPlaceholder,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import {
  useAcknowledgeAlertInstance,
  useAlertInstances,
  useAlertRules,
  useAssignAlertInstance,
  useSilences,
  useUnassignAlertInstance,
  useUnsilence,
  type AlertInstanceEntry,
} from '@/hooks/alerts';
import { useCurrentUser } from '@/hooks/_shared';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { AlertStateBadge } from '../components/alert-state-badge';
import { AlertSeverityBadge } from '../components/alert-severity-badge';
import { KeyValueFacts } from '../components/key-value-facts';
import { DeviceFilterPicker } from '../components/device-filter-picker';
import { SilenceDialog, type SilenceTarget } from '../components/silence-dialog';
import { ALERT_STATE_OPTIONS, formatAlertValue } from '../format';

export interface ActiveAlertsProps {
  ruleFilter?: string;
  stateFilter?: string;
  searchFilter?: string;
  deviceFilter?: string;
  deviceClassFilter?: string;
  labelKeyFilter?: string;
  labelValueFilter?: string;
  onFilterChange: (next: {
    ruleId?: string;
    state?: string;
    search?: string;
    device?: string;
    deviceClass?: string;
    labelKey?: string;
    labelValue?: string;
  }) => void;
}

export function ActiveAlerts({
  ruleFilter,
  stateFilter,
  searchFilter,
  deviceFilter,
  deviceClassFilter,
  labelKeyFilter,
  labelValueFilter,
  onFilterChange,
}: ActiveAlertsProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const instances = useAlertInstances({
    rule_id: ruleFilter,
    state: stateFilter && stateFilter !== 'all' ? stateFilter : undefined,
    search: searchFilter,
    label_key: deviceFilter ? 'device_id' : labelKeyFilter,
    label_value: deviceFilter ?? labelValueFilter,
    device_class: deviceClassFilter,
  });
  const rules = useAlertRules();
  const silences = useSilences();
  const acknowledge = useAcknowledgeAlertInstance();
  const assign = useAssignAlertInstance();
  const unassign = useUnassignAlertInstance();
  const unsilence = useUnsilence();
  const currentUser = useCurrentUser();
  const [silenceTarget, setSilenceTarget] = useState<SilenceTarget | null>(null);

  const ruleNames = useMemo(() => {
    const names = new Map<string, string>();
    for (const rule of rules.data?.rules ?? []) names.set(rule.id ?? '', rule.name || rule.id || '');
    return names;
  }, [rules.data?.rules]);

  const ruleOptions = useMemo(
    () => [
      { value: '', label: 'All rules' },
      ...(rules.data?.rules ?? []).map((rule) => ({
        value: rule.id ?? '',
        label: rule.name || rule.id || 'Rule',
      })),
    ],
    [rules.data?.rules],
  );

  if (instances.isLoading) return <LoadingPlaceholder text="Loading active alerts…" />;

  if (instances.isError) {
    return (
      <ApiErrorSurface
        title="Could not load active alerts"
        error={instances.error}
        onRetry={() => void instances.refetch()}
      />
    );
  }

  const rows = instances.data?.instances ?? [];
  const activeSilences = silences.data?.silences ?? [];

  const doAcknowledge = async (entry: AlertInstanceEntry) => {
    if (!entry.id) return;
    try {
      await acknowledge.mutateAsync({ id: entry.id });
      notifySuccess('Alert acknowledged', entry.rule_name || entry.rule_id);
    } catch (err) {
      notifyError('Could not acknowledge the alert', describeError(err));
    }
  };

  const assignToMe = async (entry: AlertInstanceEntry) => {
    if (!entry.id || !currentUser?.id) return;
    try {
      await assign.mutateAsync({ id: entry.id, data: { user_id: currentUser.id } });
      notifySuccess('Alert assigned', entry.rule_name || entry.rule_id);
      void instances.refetch();
    } catch (err) {
      notifyError('Could not assign the alert', describeError(err));
    }
  };

  const clearAssignment = async (entry: AlertInstanceEntry) => {
    if (!entry.id) return;
    try {
      await unassign.mutateAsync({ id: entry.id });
      notifySuccess('Alert unassigned', entry.rule_name || entry.rule_id);
      void instances.refetch();
    } catch (err) {
      notifyError('Could not unassign the alert', describeError(err));
    }
  };

  const endSilence = async (id?: string, reason?: string) => {
    if (!id) return;
    try {
      await unsilence.mutateAsync({ id });
      notifySuccess('Silence ended', reason);
    } catch (err) {
      notifyError('Could not end the silence', describeError(err));
    }
  };

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <input
          className={styles.search}
          type="search"
          value={searchFilter ?? ''}
          placeholder="Search rule or label"
          onChange={(event) => onFilterChange({ search: event.target.value || undefined })}
        />
        <Combobox
          options={ALERT_STATE_OPTIONS}
          value={stateFilter ?? 'all'}
          onChange={(next) => onFilterChange({ state: next ?? 'all' })}
          aria-label="State"
        />
        <Combobox
          options={ruleOptions}
          value={ruleFilter ?? ''}
          onChange={(next) => onFilterChange({ ruleId: next || undefined })}
          aria-label="Rule"
        />
        <DeviceFilterPicker
          value={deviceFilter}
          onChange={(device) =>
            onFilterChange({ device, labelKey: undefined, labelValue: undefined })
          }
        />
        <input
          className={styles.search}
          type="search"
          value={labelKeyFilter ?? ''}
          placeholder="Label key"
          onChange={(event) =>
            onFilterChange({ labelKey: event.target.value || undefined, device: undefined })
          }
        />
        <input
          className={styles.search}
          type="search"
          value={labelValueFilter ?? ''}
          placeholder="Label value"
          onChange={(event) => onFilterChange({ labelValue: event.target.value || undefined })}
        />
        <input
          className={styles.search}
          type="search"
          value={deviceClassFilter ?? ''}
          placeholder="Device class"
          onChange={(event) => onFilterChange({ deviceClass: event.target.value || undefined })}
        />
      </div>

      {rows.length === 0 ? (
        <EmptySurface
          illustration="activity"
          title="Nothing is active."
          detail="No instances match these filters. Rules are healthy unless a state appears here."
        />
      ) : (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>Rule</th>
                <th className={table.headCell}>Severity</th>
                <th className={table.headCell}>Labels</th>
                <th className={table.headCell}>State</th>
                <th className={table.headCell}>Value</th>
                <th className={table.headCell}>Since</th>
                <th className={table.headCell}>Evaluated</th>
                <th className={table.headCell}>Handling</th>
                <th className={table.headCell} />
              </tr>
            </thead>
            <tbody>
              {rows.map((entry) => {
                const silenced =
                  entry.silenced_until !== undefined && entry.silenced_until > Date.now();
                const acknowledged =
                  entry.acknowledged_at !== undefined && entry.acknowledged_at > 0;
                return (
                  <tr key={entry.id}>
                    <td className={table.cell}>{entry.rule_name || entry.rule_id}</td>
                    <td className={table.cell}>
                      <AlertSeverityBadge severity={entry.severity} />
                    </td>
                    <td className={table.cell}>
                      <KeyValueFacts values={entry.labels} empty="estate" />
                    </td>
                    <td className={table.cell}>
                      <AlertStateBadge state={entry.state} />
                    </td>
                    <td className={table.cell}>{formatAlertValue(entry.value)}</td>
                    <td className={table.cell}>
                      {entry.since ? formatDateTime(entry.since) : '—'}
                    </td>
                    <td className={table.cell}>
                      {entry.evaluated_at ? formatDateTime(entry.evaluated_at) : '—'}
                    </td>
                    <td className={table.cell}>
                      <div className={styles.handling}>
                        {silenced ? (
                          <Tag
                            name={`silenced until ${formatDateTime(entry.silenced_until)}`}
                            colorIndex={2}
                          />
                        ) : null}
                        {acknowledged ? (
                          <Tag
                            name={`acknowledged${entry.acknowledged_by ? ` by ${entry.acknowledged_by}` : ''}`}
                            colorIndex={1}
                          />
                        ) : null}
                        {entry.assigned_to ? (
                          <Tag
                            name={
                              currentUser?.id && entry.assigned_to === currentUser.id
                                ? 'assigned to you'
                                : `assigned to ${entry.assigned_to}`
                            }
                            colorIndex={4}
                          />
                        ) : null}
                        {!silenced && !acknowledged && !entry.assigned_to ? '—' : null}
                      </div>
                    </td>
                    <td className={table.cell}>
                      <div className={table.actions}>
                        <PermissionAction action="alerts.write">
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={acknowledged}
                            onClick={() => void doAcknowledge(entry)}
                          >
                            Acknowledge
                          </Button>
                        </PermissionAction>
                        <PermissionAction action="alerts.write">
                          {entry.assigned_to ? (
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => void clearAssignment(entry)}
                            >
                              Unassign
                            </Button>
                          ) : (
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => void assignToMe(entry)}
                            >
                              Assign to me
                            </Button>
                          )}
                        </PermissionAction>
                        <PermissionAction action="alerts.write">
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={silenced}
                            onClick={() =>
                              setSilenceTarget({
                                kind: 'instance',
                                id: entry.id ?? '',
                                label: `${entry.rule_name || entry.rule_id} ${
                                  entry.labels
                                    ? Object.entries(entry.labels)
                                        .map(([key, value]) => `${key}=${value}`)
                                        .join(', ')
                                    : ''
                                }`,
                              })
                            }
                          >
                            Silence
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
      )}

      <section className={styles.silences}>
        <h3 className={styles.sectionTitle}>Silences & maintenance windows</h3>
        {activeSilences.length === 0 ? (
          <span className={styles.muted}>No active silences.</span>
        ) : (
          <ul className={styles.silenceList}>
            {activeSilences.map((silence) => {
              const startsAt = silence.starts_at ?? 0;
              const scheduled = startsAt > Date.now();
              const scope = silence.rule_id
                ? ruleNames.get(silence.rule_id) ?? silence.rule_id
                : '—';
              return (
              <li key={silence.id} className={styles.silenceRow}>
                <span className={styles.silenceText}>
                  {scope} ({silence.labels_hash ? 'instance' : 'rule-wide'}) ·{' '}
                  {silence.reason || 'Silence'} · starts {formatDateTime(startsAt)} · ends{' '}
                  {formatDateTime(silence.ends_at)}
                  {silence.created_by ? ` · by ${silence.created_by}` : ''}
                  {scheduled ? <Tag name="scheduled" colorIndex={4} /> : null}
                </span>
                <PermissionAction action="alerts.write">
                  <Button
                    variant="secondary"
                    size="sm"
                    loading={unsilence.isPending}
                    onClick={() => void endSilence(silence.id, silence.reason)}
                  >
                    End silence
                  </Button>
                </PermissionAction>
              </li>
              );
            })}
          </ul>
        )}
      </section>

      <SilenceDialog
        isOpen={silenceTarget !== null}
        target={silenceTarget}
        onClose={() => setSilenceTarget(null)}
        onSilenced={() => {
          void instances.refetch();
          void silences.refetch();
        }}
      />
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  search: css({
    flex: '1 1 220px',
    minWidth: 180,
    padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
  handling: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5) }),
  silences: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  sectionTitle: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  silenceList: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
  }),
  silenceRow: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    paddingBottom: theme.spacing(1),
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    '&:last-of-type': { borderBottom: 'none', paddingBottom: 0 },
  }),
  silenceText: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
