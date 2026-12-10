import { useState } from 'react';
import { css } from '@emotion/css';
import {
  Alert,
  Button,
  Field,
  Icon,
  Input,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { describeError, parseApiError } from '@/lib/error';
import { notifySuccess } from '@/stores/toast-store';
import { useMeAuthentication, useSetPassword } from '@/hooks/authentication';

function passwordProblem(password: string): string | null {
  if (password.length < 8) return 'Use at least 8 characters.';
  if (!/[A-Z]/.test(password)) return 'Add an uppercase letter.';
  if (!/[a-z]/.test(password)) return 'Add a lowercase letter.';
  if (!/\d/.test(password)) return 'Add a number.';
  if (!/[^A-Za-z0-9]/.test(password)) return 'Add a symbol.';
  return null;
}

export function PasswordSection() {
  const styles = useStyles2(getStyles);
  const query = useMeAuthentication();
  const setPassword = useSetPassword();

  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [error, setError] = useState<string | null>(null);

  if (query.isLoading) {
    return (
      <section className={styles.card}>
        <SectionHeader hasPassword={false} />
        <LoadingPlaceholder text="Checking your password…" />
      </section>
    );
  }

  if (query.isError) {
    return (
      <section className={styles.card}>
        <SectionHeader hasPassword={false} />
        <ApiErrorSurface
          title="Could not read your password state"
          error={query.error}
          onRetry={() => void query.refetch()}
        />
      </section>
    );
  }

  const hasPassword = query.data?.has_password ?? false;

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);

    const problem = passwordProblem(next);
    if (problem) {
      setError(problem);
      return;
    }
    if (next !== confirmation) {
      setError('The two passwords do not match.');
      return;
    }

    setPassword.mutate(
      { current_password: hasPassword ? current : undefined, new_password: next },
      {
        onSuccess: () => {
          setCurrent('');
          setNext('');
          setConfirmation('');
          if (hasPassword) {
            notifySuccess('Password changed', 'Sign in again with your new password.');
            window.location.assign('/login');
            return;
          }
          notifySuccess(
            'Password set',
            'You can now sign in with your email and password.',
          );
          void query.refetch();
        },
        onError: (err) => setError(parseApiError(err).message || describeError(err)),
      },
    );
  };

  return (
    <section className={styles.card}>
      <SectionHeader hasPassword={hasPassword} />

      <form className={styles.form} onSubmit={submit} noValidate>
        {error ? (
          <Alert severity="error" title="Could not save the password">
            {error}
          </Alert>
        ) : null}

        {hasPassword ? (
          <Field label="Current password">
            <Input
              type="password"
              name="current-password"
              autoComplete="current-password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
            />
          </Field>
        ) : (
          <p className={styles.note}>
            This account signs in with a provider and has no password yet. Setting one adds email
            and password as another way in.
          </p>
        )}

        <Field label={hasPassword ? 'New password' : 'Password'}>
          <Input
            type="password"
            name="new-password"
            autoComplete="new-password"
            value={next}
            onChange={(event) => setNext(event.target.value)}
          />
        </Field>

        <Field label="Confirm password">
          <Input
            type="password"
            name="confirm-password"
            autoComplete="new-password"
            value={confirmation}
            onChange={(event) => setConfirmation(event.target.value)}
          />
        </Field>

        <p className={styles.hint}>
          At least 8 characters, with an uppercase and lowercase letter, a number and a symbol.
        </p>

        <div className={styles.actions}>
          <Button
            type="submit"
            variant="primary"
            size="sm"
            loading={setPassword.isPending}
            disabled={!next || !confirmation}
          >
            {hasPassword ? 'Change password' : 'Set password'}
          </Button>
        </div>
      </form>
    </section>
  );
}

function SectionHeader({ hasPassword }: { hasPassword: boolean }) {
  const styles = useStyles2(getStyles);

  return (
    <header className={styles.header}>
      <span className={styles.icon}>
        <Icon name="lock" size="md" />
      </span>
      <div className={styles.headerText}>
        <h3 className={styles.title}>Password</h3>
        <span className={styles.description}>
          {hasPassword
            ? 'Change the password used to sign in with your email address.'
            : 'Add a password so this account can also sign in without a provider.'}
        </span>
      </div>
    </header>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
  header: css({ display: 'flex', gap: theme.spacing(1.5), alignItems: 'flex-start' }),
  headerText: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  icon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    flexShrink: 0,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.primary.transparent,
    color: theme.colors.primary.main,
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  description: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5), maxWidth: 420 }),
  note: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  hint: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(1) }),
});
