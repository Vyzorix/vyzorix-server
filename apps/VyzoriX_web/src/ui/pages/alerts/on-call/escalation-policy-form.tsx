import { css } from '@emotion/css';
import {
  Button,
  Checkbox,
  Combobox,
  Field,
  Input,
  Modal,
  Switch,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useMemo, useState } from 'react';
import {
  useContactPoints,
} from '@/hooks/notifications/use-contact-points';
import {
  useCreateEscalationPolicy,
  useOnCallSchedules,
  useUpdateEscalationPolicy,
  type EscalationPolicy,
  type EscalationStep,
} from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

interface StepRow {
  delaySeconds: number;
  contactPointIds: string[];
  scheduleId: string;
}

export interface EscalationPolicyFormProps {
  isOpen: boolean;
  policy?: EscalationPolicy;
  onClose: () => void;
  onSaved?: () => void;
}

function toRows(steps?: EscalationStep[]): StepRow[] {
  return (steps ?? []).map((step) => ({
    delaySeconds: step.delay_seconds ?? 0,
    contactPointIds: step.contact_point_ids ?? [],
    scheduleId: step.schedule_id ?? '',
  }));
}

export function EscalationPolicyForm({ isOpen, policy, onClose, onSaved }: EscalationPolicyFormProps) {
  const styles = useStyles2(getStyles);
  const contactPoints = useContactPoints();
  const schedules = useOnCallSchedules();
  const create = useCreateEscalationPolicy();
  const update = useUpdateEscalationPolicy();
  const [name, setName] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [steps, setSteps] = useState<StepRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setError(null);
    setName(policy?.name ?? '');
    setEnabled(policy?.enabled ?? true);
    setSteps(toRows(policy?.steps));
  }, [isOpen, policy]);

  const scheduleOptions = useMemo(
    () => [
      { value: '', label: 'No schedule' },
      ...(schedules.data?.schedules ?? []).map((schedule) => ({
        value: schedule.id ?? '',
        label: schedule.name || schedule.id || 'Schedule',
      })),
    ],
    [schedules.data?.schedules],
  );

  const patchStep = (index: number, next: Partial<StepRow>) => {
    setSteps((current) => current.map((row, i) => (i === index ? { ...row, ...next } : row)));
  };

  const togglePoint = (index: number, id: string, checked: boolean) => {
    const current = steps[index]?.contactPointIds ?? [];
    patchStep(index, {
      contactPointIds: checked
        ? [...new Set([...current, id])]
        : current.filter((item) => item !== id),
    });
  };

  const submit = async () => {
    setError(null);
    if (!name.trim()) {
      setError('Name is required.');
      return;
    }
    if (steps.length === 0) {
      setError('Add at least one escalation step.');
      return;
    }
    if (steps.some((step) => step.contactPointIds.length === 0 && !step.scheduleId)) {
      setError('Every step needs a contact point or an on-call schedule.');
      return;
    }

    const request = {
      name: name.trim(),
      steps: steps.map((step) => ({
        delay_seconds: step.delaySeconds,
        contact_point_ids: step.contactPointIds,
        schedule_id: step.scheduleId,
      })),
      enabled,
    };
    try {
      if (policy?.id) {
        await update.mutateAsync({ id: policy.id, data: request });
        notifySuccess('Escalation policy updated', request.name);
      } else {
        await create.mutateAsync({ data: request });
        notifySuccess('Escalation policy created', request.name);
      }
      onSaved?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save the escalation policy', message);
    }
  };

  return (
    <Modal
      title={policy ? 'Edit escalation policy' : 'New escalation policy'}
      isOpen={isOpen}
      onDismiss={onClose}
      width={760}
    >
      <div className={styles.stack}>
        <Field label="Name" required>
          <Input value={name} onChange={(event) => setName(event.target.value)} />
        </Field>

        <div className={styles.stepHeader}>
          <span className={styles.label}>Steps</span>
          <Button
            variant="secondary"
            size="sm"
            onClick={() =>
              setSteps((current) => [
                ...current,
                { delaySeconds: current.length === 0 ? 0 : 300, contactPointIds: [], scheduleId: '' },
              ])
            }
          >
            Add step
          </Button>
        </div>

        {steps.length === 0 ? <span className={styles.muted}>No steps yet.</span> : null}
        {steps.map((step, index) => (
          <div key={index} className={styles.stepCard}>
            <div className={styles.stepHead}>
              <span className={styles.label}>Step {index + 1}</span>
              <Button
                variant="destructive"
                size="sm"
                onClick={() => setSteps((current) => current.filter((_, i) => i !== index))}
              >
                Remove
              </Button>
            </div>
            <div className={styles.stepGrid}>
              <Field label="Delay (seconds)" description="Relative to the previous step.">
                <Input
                  type="number"
                  min={0}
                  value={step.delaySeconds}
                  onChange={(event) => patchStep(index, { delaySeconds: Number(event.target.value) })}
                />
              </Field>
              <Field label="On-call schedule" description="Pages whoever is on call now.">
                <Combobox
                  options={scheduleOptions}
                  value={step.scheduleId}
                  onChange={(next) => patchStep(index, { scheduleId: next ?? '' })}
                  aria-label="On-call schedule"
                />
              </Field>
            </div>
            <div className={styles.points}>
              {(contactPoints.data?.contact_points ?? []).map((point) => (
                <Checkbox
                  key={point.id}
                  label={`${point.name ?? point.id} (${point.channel ?? 'unknown'})`}
                  checked={step.contactPointIds.includes(point.id ?? '')}
                  onChange={(event) => togglePoint(index, point.id ?? '', event.target.checked)}
                />
              ))}
            </div>
          </div>
        ))}

        <Switch label="Enabled" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} />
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
  stepHeader: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  label: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  stepCard: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  stepHead: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  stepGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  points: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1.5) }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
