import { css } from '@emotion/css';
import {
  Button,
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
  useCreateOnCallSchedule,
  useUpdateOnCallSchedule,
  type OnCallSchedule,
  type OnCallShift,
} from '@/hooks/alerts';
import { useOrganizationMembers } from '@/hooks/organization';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';

interface ShiftRow {
  userId: string;
  userName: string;
  userEmail: string;
  startsAt: string;
  endsAt: string;
}

export interface OnCallScheduleFormProps {
  isOpen: boolean;
  schedule?: OnCallSchedule;
  onClose: () => void;
  onSaved?: () => void;
}

function toDateTimeLocal(ms?: number): string {
  if (!ms) return '';
  const date = new Date(ms);
  date.setMinutes(date.getMinutes() - date.getTimezoneOffset());
  return date.toISOString().slice(0, 16);
}

function toRows(shifts?: OnCallShift[]): ShiftRow[] {
  return (shifts ?? []).map((shift) => ({
    userId: shift.user_id ?? '',
    userName: shift.user_name ?? '',
    userEmail: shift.user_email ?? '',
    startsAt: toDateTimeLocal(shift.starts_at),
    endsAt: toDateTimeLocal(shift.ends_at),
  }));
}

export function OnCallScheduleForm({ isOpen, schedule, onClose, onSaved }: OnCallScheduleFormProps) {
  const styles = useStyles2(getStyles);
  const organizationId = useCurrentOrganizationId();
  const members = useOrganizationMembers(organizationId ?? undefined);
  const create = useCreateOnCallSchedule();
  const update = useUpdateOnCallSchedule();
  const [name, setName] = useState('');
  const [timezone, setTimezone] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [shifts, setShifts] = useState<ShiftRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    setError(null);
    setName(schedule?.name ?? '');
    setTimezone(schedule?.timezone ?? '');
    setEnabled(schedule?.enabled ?? true);
    setShifts(toRows(schedule?.shifts));
  }, [isOpen, schedule]);

  const memberOptions = useMemo(
    () => [
      { value: '', label: 'Select a member' },
      ...(members.data?.members ?? []).map((member) => ({
        value: member.user_id ?? '',
        label: member.user_name || member.user_email || member.user_id || 'Member',
      })),
    ],
    [members.data?.members],
  );

  const patchShift = (index: number, next: Partial<ShiftRow>) => {
    setShifts((current) => current.map((row, i) => (i === index ? { ...row, ...next } : row)));
  };

  const selectMember = (index: number, userId: string) => {
    const member = (members.data?.members ?? []).find((item) => item.user_id === userId);
    patchShift(index, {
      userId,
      userName: member?.user_name ?? '',
      userEmail: member?.user_email ?? '',
    });
  };

  const submit = async () => {
    setError(null);
    if (!name.trim()) {
      setError('Name is required.');
      return;
    }
    const payload = shifts
      .filter((shift) => shift.userId && shift.startsAt && shift.endsAt)
      .map((shift) => ({
        user_id: shift.userId,
        user_name: shift.userName,
        user_email: shift.userEmail,
        starts_at: new Date(shift.startsAt).getTime(),
        ends_at: new Date(shift.endsAt).getTime(),
      }));
    if (payload.some((shift) => shift.ends_at <= shift.starts_at)) {
      setError('Every shift must end after it starts.');
      return;
    }

    const request = { name: name.trim(), timezone: timezone.trim(), shifts: payload, enabled };
    try {
      if (schedule?.id) {
        await update.mutateAsync({ id: schedule.id, data: request });
        notifySuccess('On-call schedule updated', request.name);
      } else {
        await create.mutateAsync({ data: request });
        notifySuccess('On-call schedule created', request.name);
      }
      onSaved?.();
      onClose();
    } catch (err) {
      const message = describeError(err);
      setError(message);
      notifyError('Could not save the on-call schedule', message);
    }
  };

  return (
    <Modal
      title={schedule ? 'Edit on-call schedule' : 'New on-call schedule'}
      isOpen={isOpen}
      onDismiss={onClose}
      width={720}
    >
      <div className={styles.stack}>
        <Field label="Name" required>
          <Input value={name} onChange={(event) => setName(event.target.value)} />
        </Field>
        <Field label="Timezone" description="Display hint, e.g. Europe/London.">
          <Input value={timezone} onChange={(event) => setTimezone(event.target.value)} />
        </Field>

        <div className={styles.shiftHeader}>
          <span className={styles.label}>Shifts</span>
          <Button
            variant="secondary"
            size="sm"
            onClick={() =>
              setShifts((current) => [
                ...current,
                { userId: '', userName: '', userEmail: '', startsAt: '', endsAt: '' },
              ])
            }
          >
            Add shift
          </Button>
        </div>

        {shifts.length === 0 ? <span className={styles.muted}>No shifts yet.</span> : null}
        {shifts.map((shift, index) => (
          <div key={index} className={styles.shiftRow}>
            <Combobox
              options={memberOptions}
              value={shift.userId}
              onChange={(next) => selectMember(index, next ?? '')}
              aria-label="Shift member"
            />
            <input
              className={styles.date}
              type="datetime-local"
              value={shift.startsAt}
              aria-label="Shift start"
              onChange={(event) => patchShift(index, { startsAt: event.target.value })}
            />
            <input
              className={styles.date}
              type="datetime-local"
              value={shift.endsAt}
              aria-label="Shift end"
              onChange={(event) => patchShift(index, { endsAt: event.target.value })}
            />
            <Button
              variant="destructive"
              size="sm"
              onClick={() => setShifts((current) => current.filter((_, i) => i !== index))}
            >
              Remove
            </Button>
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
            {schedule ? 'Save schedule' : 'Create schedule'}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  shiftHeader: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  label: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  shiftRow: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(180px, 2fr) minmax(150px, 1fr) minmax(150px, 1fr) auto',
    gap: theme.spacing(0.75),
    alignItems: 'center',
  }),
  date: css({
    padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.medium}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    fontFamily: 'inherit',
    fontSize: theme.typography.sm.fontSize,
  }),
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1) }),
  error: css({ margin: 0, color: 'var(--vyzorix-color-error, #e5484d)', fontSize: theme.typography.sm.fontSize }),
});
