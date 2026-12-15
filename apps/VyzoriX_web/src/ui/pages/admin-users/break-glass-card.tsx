import { css } from '@emotion/css';
import { useState } from 'react';
import {
  Button,
  Combobox,
  Input,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { useStartImpersonation } from '@/hooks/security/use-impersonation';

const DURATIONS = [
  { value: '5', label: '5 minutes' },
  { value: '15', label: '15 minutes' },
  { value: '30', label: '30 minutes' },
];

/**
 * Starts a break-glass session. The server demands a reason, a fresh step-up and
 * a hard expiry, and it tells the member; this card only collects the two facts
 * the server cannot infer.
 */
export function BreakGlassCard({ userId }: { userId: string }) {
  const styles = useStyles2(getStyles);
  const { start, isStarting, error } = useStartImpersonation();
  const [reason, setReason] = useState('');
  const [ttl, setTtl] = useState('15');

  const trimmed = reason.trim();
  const valid = trimmed.length >= 8;

  return (
    <div>
      <h3 className={styles.heading}>Break-glass access</h3>
      <p className={styles.hint}>
        Act as this member for a short, audited session. You need a fresh confirmation, the
        session expires on its own, and the member is told it happened.
      </p>
      <div className={styles.form}>
        <label className={styles.field}>
          <span className={styles.label}>Reason (at least 8 characters)</span>
          <Input
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder="Why you need to act as this member"
            aria-label="Reason for break-glass access"
          />
        </label>
        <label className={styles.field}>
          <span className={styles.label}>Duration</span>
          <Combobox
            options={DURATIONS}
            value={ttl}
            onChange={(next) => setTtl(next ?? '15')}
            aria-label="Break-glass duration"
          />
        </label>
        <Button
          variant="secondary"
          onClick={() => void start(userId, trimmed, Number(ttl))}
          disabled={!valid || isStarting}
          loading={isStarting}
        >
          Start break-glass session
        </Button>
      </div>
      {error ? (
        <Text variant="sm" color="error">
          {describeError(error)}
        </Text>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  heading: css({
    margin: 0,
    marginBottom: theme.spacing(1),
    fontSize: theme.typography.h6.fontSize,
  }),
  hint: css({
    margin: 0,
    marginBottom: theme.spacing(1.5),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  form: css({
    display: 'flex',
    alignItems: 'flex-end',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  field: css({ display: 'flex', flexDirection: 'column', gap: 4, minWidth: 240 }),
  label: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
