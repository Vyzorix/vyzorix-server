import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  Field,
  InfoBox,
  Input,
  Modal,
  Switch,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import {
  useAlertRules,
  useCreateAlertRule,
  usePreviewAlertRule,
  useUpdateAlertRule,
  type AlertPreviewResult,
  type AlertRule,
  type AlertRuleRequest,
} from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  ALERT_CONDITION_OPTIONS,
  ALERT_METRIC_OPTIONS,
  GROUP_BY_OPTIONS,
  NO_DATA_OPTIONS,
  ON_ERROR_OPTIONS,
  RULE_KIND_OPTIONS,
  SEVERITY_OPTIONS,
  SLO_METRIC_OPTIONS,
  formatAlertValue,
  type AlertSeverity,
} from '../format';
import { ALERT_TEMPLATES } from '../templates';
import { KeyValueEditor } from './key-value-editor';
import { KeyValueFacts } from './key-value-facts';

export type AlertRuleFormMode = 'create' | 'edit' | 'duplicate';

export interface AlertRuleFormProps {
  isOpen: boolean;
  mode: AlertRuleFormMode;
  rule?: AlertRule;
  onClose: () => void;
  onSaved?: () => void;
}

const EMPTY: AlertRuleRequest = {
  name: '',
  metric: 'device_offline_count',
  condition: 'gt',
  severity: 'warning',
  group_by: '',
  kind: 'threshold',
  slo_target: 99,
  slo_window_seconds: 2592000,
  slo_short_window_seconds: 300,
  slo_long_window_seconds: 3600,
  labels: {},
  annotations: {},
  threshold: 1,
  for_seconds: 0,
  notify_interval_seconds: 0,
  on_no_data: 'ignore',
  on_error: 'error',
  webhook_url: '',
  enabled: true,
};

export function AlertRuleForm({ isOpen, mode, rule, onClose, onSaved }: AlertRuleFormProps) {
  const styles = useStyles2(getStyles);
  const create = useCreateAlertRule();
  const update = useUpdateAlertRule();
  const preview = usePreviewAlertRule();
  const rules = useAlertRules();
  const [form, setForm] = useState<AlertRuleRequest>(EMPTY);
  const [error, setError] = useState<string | null>(null);
  const [templateId, setTemplateId] = useState('');
  const [previewResult, setPreviewResult] = useState<AlertPreviewResult | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setError(null);
    setTemplateId('');
    setPreviewResult(null);
    if (rule && (mode === 'edit' || mode === 'duplicate')) {
      setForm({
        name: mode === 'duplicate' ? `${rule.name ?? ''} (copy)` : rule.name ?? '',
        metric: rule.metric ?? 'device_offline_count',
        condition: rule.condition ?? 'gt',
        severity: rule.severity ?? 'warning',
        group_by: rule.group_by ?? '',
        kind: rule.kind ?? 'threshold',
        slo_target: rule.slo_target ?? 99,
        slo_window_seconds: rule.slo_window_seconds ?? 2592000,
        slo_short_window_seconds: rule.slo_short_window_seconds ?? 300,
        slo_long_window_seconds: rule.slo_long_window_seconds ?? 3600,
        labels: rule.labels ?? {},
        annotations: rule.annotations ?? {},
        threshold: rule.threshold ?? 0,
        for_seconds: rule.for_seconds ?? 0,
        notify_interval_seconds: rule.notify_interval_seconds ?? 0,
        on_no_data: rule.on_no_data ?? 'ignore',
        on_error: rule.on_error ?? 'error',
        webhook_url: rule.webhook_url ?? '',
        enabled: rule.enabled ?? true,
      });
    } else {
      setForm(EMPTY);
    }
  }, [isOpen, mode, rule]);

  const patch = (next: Partial<AlertRuleRequest>) => setForm((current) => ({ ...current, ...next }));

  const changeKind = (next: string) => {
    if (next === 'slo') {
      patch({
        kind: 'slo',
        metric: 'command_success_rate',
        condition: 'gt',
        threshold: 1,
        group_by: '',
      });
    } else {
      patch({ kind: 'threshold' });
    }
  };

  const isSLO = form.kind === 'slo';

  const applyTemplate = (id: string) => {
    setTemplateId(id);
    const template = ALERT_TEMPLATES.find((item) => item.id === id);
    if (!template) return;
    setForm((current) => ({ ...current, ...template.request, name: template.name }));
    setPreviewResult(null);
  };

  const duplicateName =
    (form.name ?? '').trim() !== '' &&
    (rules.data?.rules ?? []).some(
      (candidate) =>
        candidate.id !== rule?.id &&
        (candidate.name ?? '').trim().toLowerCase() === (form.name ?? '').trim().toLowerCase(),
    );

  const runPreview = async () => {
    setError(null);
    if (!form.name?.trim()) {
      setError('Name is required.');
      return;
    }
    try {
      const result = await preview.mutateAsync({ data: form });
      setPreviewResult(result);
    } catch (err) {
      setError(describeError(err));
    }
  };

  const submit = async () => {
    setError(null);
    if (!form.name?.trim()) {
      setError('Name is required.');
      return;
    }
    if (!Number.isFinite(form.threshold)) {
      setError('Threshold must be a number.');
      return;
    }
    if ((form.for_seconds ?? 0) < 0 || (form.notify_interval_seconds ?? 0) < 0) {
      setError('Durations cannot be negative.');
      return;
    }
    if ((form.webhook_url ?? '').trim() !== '') {
      try {
        const parsed = new URL((form.webhook_url ?? '').trim());
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') throw new Error('scheme');
      } catch {
        setError('Webhook URL must be a valid http(s) URL.');
        return;
      }
    }

    try {
      if (mode === 'edit' && rule?.id) {
        await update.mutateAsync({ id: rule.id, data: form });
        notifySuccess('Rule updated', form.name);
      } else {
        await create.mutateAsync({ data: form });
        notifySuccess('Rule created', form.name);
      }
      onSaved?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save the rule', message);
    }
  };

  const title =
    mode === 'edit' ? 'Edit alert rule' : mode === 'duplicate' ? 'Duplicate alert rule' : 'New alert rule';

  return (
    <Modal title={title} isOpen={isOpen} onDismiss={onClose} width={680}>
      <div className={styles.stack}>
        {mode === 'create' ? (
          <Field label="Template" description="Start from a preset, then edit any field.">
            <Combobox
              options={[
                { value: '', label: 'Start from scratch' },
                ...ALERT_TEMPLATES.map((template) => ({
                  value: template.id,
                  label: template.name,
                })),
              ]}
              value={templateId}
              onChange={(next) => applyTemplate(next ?? '')}
              aria-label="Template"
            />
          </Field>
        ) : null}

        <Field label="Name" required>
          <Input value={form.name ?? ''} onChange={(event) => patch({ name: event.target.value })} />
        </Field>

        {duplicateName ? (
          <InfoBox title="A rule with this name already exists">
            Duplicate names are allowed, but they make the rule list harder to scan.
          </InfoBox>
        ) : null}

        <div className={styles.grid}>
          <Field label="Rule kind" description="Threshold rules compare a metric; SLO rules alert on burn rate.">
            <Combobox
              options={RULE_KIND_OPTIONS}
              value={form.kind ?? 'threshold'}
              onChange={(next) => changeKind(next ?? 'threshold')}
              aria-label="Rule kind"
            />
          </Field>
          <Field label="Severity" description="Drives routing: policies match on it.">
            <Combobox
              options={SEVERITY_OPTIONS}
              value={form.severity ?? 'warning'}
              onChange={(next) => patch({ severity: (next as AlertSeverity) ?? 'warning' })}
              aria-label="Severity"
            />
          </Field>
          {!isSLO ? (
            <Field label="Group by" description="How many instances the rule tracks.">
              <Combobox
                options={GROUP_BY_OPTIONS}
                value={form.group_by ?? ''}
                onChange={(next) => patch({ group_by: next ?? '' })}
                aria-label="Group by"
              />
            </Field>
          ) : null}
          <Field label="Metric">
            <Combobox
              options={isSLO ? SLO_METRIC_OPTIONS : ALERT_METRIC_OPTIONS}
              value={form.metric ?? (isSLO ? 'command_success_rate' : 'device_offline_count')}
              onChange={(next) =>
                patch({ metric: next ?? (isSLO ? 'command_success_rate' : 'device_offline_count') })
              }
              aria-label="Metric"
            />
          </Field>
          {isSLO ? (
            <>
              <Field label="SLO target (%)" description="The percentage of good events to hold.">
                <Input
                  type="number"
                  step="0.01"
                  value={form.slo_target ?? 99}
                  onChange={(event) => patch({ slo_target: Number(event.target.value) })}
                />
              </Field>
              <Field label="SLO window (seconds)" description="The error-budget window.">
                <Input
                  type="number"
                  min={1}
                  value={form.slo_window_seconds ?? 2592000}
                  onChange={(event) => patch({ slo_window_seconds: Number(event.target.value) })}
                />
              </Field>
              <Field label="Short burn window (seconds)" description="Fast-burn detector.">
                <Input
                  type="number"
                  min={1}
                  value={form.slo_short_window_seconds ?? 300}
                  onChange={(event) => patch({ slo_short_window_seconds: Number(event.target.value) })}
                />
              </Field>
              <Field label="Long burn window (seconds)" description="Slow-burn detector.">
                <Input
                  type="number"
                  min={1}
                  value={form.slo_long_window_seconds ?? 3600}
                  onChange={(event) => patch({ slo_long_window_seconds: Number(event.target.value) })}
                />
              </Field>
            </>
          ) : null}
          <Field label={isSLO ? 'Burn-rate condition' : 'Condition'}>
            <Combobox
              options={ALERT_CONDITION_OPTIONS}
              value={form.condition ?? 'gt'}
              onChange={(next) => patch({ condition: next ?? 'gt' })}
              aria-label="Condition"
            />
          </Field>
          <Field label={isSLO ? 'Burn-rate threshold' : 'Threshold'}>
            <Input
              type="number"
              step="any"
              value={form.threshold ?? 0}
              onChange={(event) => patch({ threshold: Number(event.target.value) })}
            />
          </Field>
          <Field label="Pending (seconds)" description="How long the breach must hold before firing.">
            <Input
              type="number"
              min={0}
              value={form.for_seconds ?? 0}
              onChange={(event) => patch({ for_seconds: Number(event.target.value) })}
            />
          </Field>
          <Field label="Repeat interval (seconds)" description="Minimum gap between repeat notifications.">
            <Input
              type="number"
              min={0}
              value={form.notify_interval_seconds ?? 0}
              onChange={(event) => patch({ notify_interval_seconds: Number(event.target.value) })}
            />
          </Field>
          <Field label="On no data">
            <Combobox
              options={NO_DATA_OPTIONS}
              value={form.on_no_data ?? 'ignore'}
              onChange={(next) => patch({ on_no_data: next ?? 'ignore' })}
              aria-label="On no data"
            />
          </Field>
          <Field label="On error">
            <Combobox
              options={ON_ERROR_OPTIONS}
              value={form.on_error ?? 'error'}
              onChange={(next) => patch({ on_error: next ?? 'error' })}
              aria-label="On error"
            />
          </Field>
        </div>

        <Field
          label="Webhook URL"
          description="Optional legacy destination. Contact points are preferred for new rules."
        >
          <Input
            type="url"
            value={form.webhook_url ?? ''}
            onChange={(event) => patch({ webhook_url: event.target.value })}
            placeholder="https://…"
          />
        </Field>

        <KeyValueEditor
          label="Labels"
          description="Static labels attached to every instance. Routing policies can match them; instance labels such as device_class win on a collision."
          value={form.labels ?? {}}
          onChange={(next) => patch({ labels: next })}
          keyPlaceholder="team"
          valuePlaceholder="platform"
          addLabel="Add label"
        />

        <KeyValueEditor
          label="Annotations"
          description="Operator notes such as a runbook link or a short summary. Included in notifications."
          value={form.annotations ?? {}}
          onChange={(next) => patch({ annotations: next })}
          keyPlaceholder="runbook"
          valuePlaceholder="https://…"
          addLabel="Add annotation"
        />

        <Switch
          label="Enabled"
          checked={form.enabled ?? true}
          onChange={(event) => patch({ enabled: event.target.checked })}
        />

        {previewResult ? (
          <div className={styles.preview}>
            <span className={styles.previewTitle}>Preview</span>
            {previewResult.error ? (
              <InfoBox title="Preview failed">{previewResult.error}</InfoBox>
            ) : (previewResult.series ?? []).length === 0 ? (
              <span className={styles.previewMuted}>No metric series returned.</span>
            ) : (
              <table className={styles.previewTable}>
                <thead>
                  <tr>
                    <th>Labels</th>
                    <th>Value</th>
                    <th>Result</th>
                  </tr>
                </thead>
                <tbody>
                  {(previewResult.series ?? []).map((series, index) => (
                    <tr key={index}>
                      <td>
                        <KeyValueFacts values={series.labels} empty="estate" />
                      </td>
                      <td>{formatAlertValue(series.value)}</td>
                      <td>
                        {series.no_data ? (
                          <Tag name="no data" colorIndex={4} />
                        ) : series.breached ? (
                          <Tag name="breached" colorIndex={3} />
                        ) : (
                          <Tag name="ok" colorIndex={1} />
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        ) : null}

        {error ? <p className={styles.error}>{error}</p> : null}

        <div className={styles.actions}>
          <Button
            variant="secondary"
            size="sm"
            loading={preview.isPending}
            onClick={() => void runPreview()}
          >
            Preview
          </Button>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={create.isPending || update.isPending}
            onClick={() => void submit()}
          >
            {mode === 'edit' ? 'Save rule' : 'Create rule'}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
  preview: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
  }),
  previewTitle: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  previewMuted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  previewTable: css({
    width: '100%',
    borderCollapse: 'collapse',
    fontSize: theme.typography.sm.fontSize,
    '& th, & td': { textAlign: 'left', padding: `${theme.spacing(0.25)} ${theme.spacing(0.5)}` },
  }),
});
