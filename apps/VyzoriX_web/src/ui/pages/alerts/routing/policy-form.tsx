import { css } from '@emotion/css';
import {
  Button,
  Checkbox,
  Combobox,
  Field,
  InfoBox,
  Input,
  Modal,
  Switch,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useMemo, useState } from 'react';
import {
  useAlertRules,
  useCreateNotificationPolicy,
  useEscalationPolicies,
  useUpdateNotificationPolicy,
  type NotificationPolicy,
  type NotificationPolicyRequest,
} from '@/hooks/alerts';
import { useContactPoints } from '@/hooks/notifications/use-contact-points';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { SEVERITY_OPTIONS, type AlertSeverity } from '../format';
import { KeyValueEditor } from '../components/key-value-editor';

export interface PolicyFormProps {
  isOpen: boolean;
  policy?: NotificationPolicy;
  onClose: () => void;
  onSaved?: () => void;
}

const EMPTY: NotificationPolicyRequest = {
  name: '',
  enabled: true,
  order: 0,
  rule_id: '',
  escalation_policy_id: '',
  severities: [],
  match_labels: {},
  contact_point_ids: [],
};

export function PolicyForm({ isOpen, policy, onClose, onSaved }: PolicyFormProps) {
  const styles = useStyles2(getStyles);
  const create = useCreateNotificationPolicy();
  const update = useUpdateNotificationPolicy();
  const contactPoints = useContactPoints();
  const rules = useAlertRules();
  const escalations = useEscalationPolicies();

  const [form, setForm] = useState<NotificationPolicyRequest>(EMPTY);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setError(null);
    setForm(
      policy
        ? {
            name: policy.name ?? '',
            enabled: policy.enabled ?? true,
            order: policy.order ?? 0,
            rule_id: policy.rule_id ?? '',
            escalation_policy_id: policy.escalation_policy_id ?? '',
            severities: policy.severities ?? [],
            match_labels: policy.match_labels ?? {},
            contact_point_ids: policy.contact_point_ids ?? [],
          }
        : EMPTY,
    );
  }, [isOpen, policy]);

  const points = useMemo(
    () => contactPoints.data?.contact_points ?? [],
    [contactPoints.data?.contact_points],
  );
  const pointName = useMemo(() => {
    const map = new Map<string, string>();
    for (const point of points) map.set(point.id ?? '', point.name ?? point.id ?? '');
    return map;
  }, [points]);

  const ruleOptions = useMemo(
    () => [
      { value: '', label: 'Any rule' },
      ...(rules.data?.rules ?? []).map((rule) => ({
        value: rule.id ?? '',
        label: rule.name || rule.id || 'Rule',
      })),
    ],
    [rules.data?.rules],
  );

  const knownPointIds = useMemo(() => new Set(points.map((point) => point.id ?? '')), [points]);
  const missingPointIds = (form.contact_point_ids ?? []).filter((id) => !knownPointIds.has(id));
  const ruleIdKnown =
    !form.rule_id || ruleOptions.some((option) => option.value === form.rule_id);
  const selectedDisabledPoint = (form.contact_point_ids ?? []).some(
    (id) => points.find((point) => point.id === id)?.enabled === false,
  );

  const patch = (next: Partial<NotificationPolicyRequest>) =>
    setForm((current) => ({ ...current, ...next }));

  const toggleSeverity = (severity: AlertSeverity, checked: boolean) => {
    const current = form.severities ?? [];
    patch({
      severities: checked
        ? [...new Set([...current, severity])]
        : current.filter((item) => item !== severity),
    });
  };

  const togglePoint = (id: string, checked: boolean) => {
    const current = form.contact_point_ids ?? [];
    patch({
      contact_point_ids: checked
        ? [...new Set([...current, id])]
        : current.filter((item) => item !== id),
    });
  };

  const submit = async () => {
    setError(null);
    if (!form.name?.trim()) {
      setError('Name is required.');
      return;
    }
    if ((form.order ?? 0) < 0) {
      setError('Order cannot be negative.');
      return;
    }
    if (form.enabled && (form.contact_point_ids ?? []).length === 0) {
      setError('An enabled policy needs at least one contact point.');
      return;
    }
    const emptyMatcher = Object.entries(form.match_labels ?? {}).find(
      ([key, value]) => key.trim() !== '' && value.trim() === '',
    );
    if (emptyMatcher) {
      setError(`Match label "${emptyMatcher[0]}" needs a value.`);
      return;
    }
    if (!ruleIdKnown) {
      setError('The selected rule no longer exists. Choose another rule or clear the filter.');
      return;
    }

    const request: NotificationPolicyRequest = {
      name: form.name.trim(),
      enabled: form.enabled ?? true,
      order: form.order ?? 0,
      rule_id: form.rule_id ?? '',
      escalation_policy_id: form.escalation_policy_id ?? '',
      severities: form.severities ?? [],
      match_labels: form.match_labels ?? {},
      contact_point_ids: form.contact_point_ids ?? [],
    };

    try {
      if (policy?.id) {
        await update.mutateAsync({ id: policy.id, data: request });
        notifySuccess('Routing policy updated', request.name);
      } else {
        await create.mutateAsync({ data: request });
        notifySuccess('Routing policy created', request.name);
      }
      onSaved?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save the routing policy', message);
    }
  };

  return (
    <Modal
      title={policy ? 'Edit routing policy' : 'New routing policy'}
      isOpen={isOpen}
      onDismiss={onClose}
      width={720}
    >
      <div className={styles.stack}>
        <Field label="Name" required>
          <Input value={form.name ?? ''} onChange={(event) => patch({ name: event.target.value })} />
        </Field>

        <div className={styles.grid}>
          <Field label="Order" description="Lower runs first. The first match wins.">
            <Input
              type="number"
              min={0}
              value={form.order ?? 0}
              onChange={(event) => patch({ order: Number(event.target.value) })}
            />
          </Field>
          <Field label="Rule" description="Leave as Any rule to match every rule.">
            <Combobox
              options={ruleOptions}
              value={form.rule_id ?? ''}
              onChange={(next) => patch({ rule_id: next ?? '' })}
              aria-label="Rule"
            />
          </Field>
          <Field label="Escalation policy" description="Optional. When set, the chain replaces the direct destinations.">
            <Combobox
              options={[
                { value: '', label: 'No escalation' },
                ...(escalations.data?.policies ?? []).map((policy) => ({
                  value: policy.id ?? '',
                  label: policy.name || policy.id || 'Policy',
                })),
              ]}
              value={form.escalation_policy_id ?? ''}
              onChange={(next) => patch({ escalation_policy_id: next ?? '' })}
              aria-label="Escalation policy"
            />
          </Field>
        </div>

        <div className={styles.field}>
          <span className={styles.label}>Severities</span>
          <span className={styles.description}>None selected matches every severity.</span>
          <div className={styles.checks}>
            {SEVERITY_OPTIONS.map((option) => (
              <Checkbox
                key={option.value}
                label={option.label}
                checked={(form.severities ?? []).includes(option.value)}
                onChange={(event) => toggleSeverity(option.value, event.target.checked)}
              />
            ))}
          </div>
        </div>

        <KeyValueEditor
          label="Match labels"
          description="Every entry must match the merged rule + instance labels. Empty matches any label set."
          value={form.match_labels ?? {}}
          onChange={(next) => patch({ match_labels: next })}
          keyPlaceholder="team"
          valuePlaceholder="platform"
          addLabel="Add matcher"
        />

        <div className={styles.field}>
          <span className={styles.label}>Contact points</span>
          <span className={styles.description}>The first matching policy delivers to these.</span>
          {points.length === 0 ? (
            <InfoBox title="No contact points yet">
              Create a contact point before routing to it.
            </InfoBox>
          ) : (
            <div className={styles.checks}>
              {points.map((point) => (
                <Checkbox
                  key={point.id}
                  label={`${point.name ?? point.id} (${point.channel ?? 'unknown'}${point.enabled === false ? ', disabled' : ''})`}
                  checked={(form.contact_point_ids ?? []).includes(point.id ?? '')}
                  onChange={(event) => togglePoint(point.id ?? '', event.target.checked)}
                />
              ))}
            </div>
          )}
          {missingPointIds.length > 0 ? (
            <div className={styles.missing}>
              {missingPointIds.map((id) => (
                <div key={id} className={styles.missingRow}>
                  <span className={styles.warning}>
                    Contact point {id} no longer exists. Remove it to save this policy.
                  </span>
                  <Button variant="secondary" size="sm" onClick={() => togglePoint(id, false)}>
                    Remove
                  </Button>
                </div>
              ))}
            </div>
          ) : null}
          {selectedDisabledPoint ? (
            <span className={styles.warning}>
              Disabled destinations are skipped when alerts are delivered.
            </span>
          ) : null}
          {!ruleIdKnown ? (
            <div className={styles.missingRow}>
              <span className={styles.warning}>
                The selected rule no longer exists. Choose another rule or clear the filter.
              </span>
              <Button variant="secondary" size="sm" onClick={() => patch({ rule_id: '' })}>
                Clear rule filter
              </Button>
            </div>
          ) : null}
          {(form.contact_point_ids ?? []).length > 0 ? (
            <span className={styles.description}>
              Delivering to:{' '}
              {(form.contact_point_ids ?? []).map((id) => pointName.get(id) ?? id).join(', ')}
            </span>
          ) : null}
        </div>

        <Switch
          label="Enabled"
          checked={form.enabled ?? true}
          onChange={(event) => patch({ enabled: event.target.checked })}
        />

        {error ? <p className={styles.error}>{error}</p> : null}

        <div className={styles.actions}>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={create.isPending || update.isPending}
            onClick={() => void submit()}
          >
            {policy ? 'Save policy' : 'Create policy'}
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
  field: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.75) }),
  label: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  description: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  checks: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5) }),
  missing: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  missingRow: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  warning: css({ color: theme.colors.warning.text, fontSize: theme.typography.sm.fontSize }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
