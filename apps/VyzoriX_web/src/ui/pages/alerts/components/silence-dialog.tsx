import { css } from '@emotion/css';
import { Button, Combobox, Field, Input, Modal, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useEffect, useState } from 'react';
import { useSilenceInstance, useSilenceRule } from '@/hooks/alerts';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

export interface SilenceTarget {
  kind: 'rule' | 'instance';
  id: string;
  label: string;
}

export interface SilenceDialogProps {
  isOpen: boolean;
  target: SilenceTarget | null;
  onClose: () => void;
  onSilenced?: () => void;
}

const START_OPTIONS = [
  { value: '0', label: 'Now' },
  { value: '60', label: 'In 1 hour' },
  { value: '240', label: 'In 4 hours' },
  { value: '1440', label: 'Tomorrow' },
];

const DURATION_OPTIONS = [
  { value: '15', label: '15 minutes' },
  { value: '60', label: '1 hour' },
  { value: '240', label: '4 hours' },
  { value: '1440', label: '24 hours' },
  { value: '10080', label: '7 days' },
];

export function SilenceDialog({ isOpen, target, onClose, onSilenced }: SilenceDialogProps) {
  const styles = useStyles2(getStyles);
  const silenceRule = useSilenceRule();
  const silenceInstance = useSilenceInstance();
  const [reason, setReason] = useState('');
  const [startsIn, setStartsIn] = useState('0');
  const [minutes, setMinutes] = useState('60');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setReason('');
    setStartsIn('0');
    setMinutes('60');
    setError(null);
  }, [isOpen, target]);

  const submit = async () => {
    if (!target) return;
    setError(null);
    if (!reason.trim()) {
      setError('A reason is required.');
      return;
    }
    const startsAt = Date.now() + Number(startsIn) * 60_000;
    const endsAt = startsAt + Number(minutes) * 60_000;
    const data = { reason: reason.trim(), starts_at: startsAt, ends_at: endsAt };

    try {
      if (target.kind === 'rule') {
        await silenceRule.mutateAsync({ id: target.id, data });
      } else {
        await silenceInstance.mutateAsync({ id: target.id, data });
      }
      notifySuccess('Silence created', target.label);
      onSilenced?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not create the silence', message);
    }
  };

  return (
    <Modal
      title={
        target?.kind === 'rule'
          ? 'Silence or schedule this rule'
          : 'Silence or schedule this instance'
      }
      isOpen={isOpen}
      onDismiss={onClose}
      width={520}
    >
      <div className={styles.stack}>
        <p className={styles.intro}>
          Delivery is suppressed until the silence ends. The alert keeps its state and stays
          visible.
        </p>
        <Field label="Target">
          <span className={styles.target}>{target?.label ?? '—'}</span>
        </Field>
        <Field label="Reason" required>
          <Input
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder="Maintenance window"
            maxLength={500}
          />
        </Field>
        <Field label="Starts" description="A future start is a maintenance window.">
          <Combobox
            options={START_OPTIONS}
            value={startsIn}
            onChange={(next) => setStartsIn(next ?? '0')}
            aria-label="Starts"
          />
        </Field>
        <Field label="Duration">
          <Combobox
            options={DURATION_OPTIONS}
            value={minutes}
            onChange={(next) => setMinutes(next ?? '60')}
            aria-label="Duration"
          />
        </Field>
        {error ? <p className={styles.error}>{error}</p> : null}
        <div className={styles.actions}>
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={silenceRule.isPending || silenceInstance.isPending}
            onClick={() => void submit()}
          >
            Create silence
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  intro: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  target: css({ color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize, overflowWrap: 'anywhere' }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
