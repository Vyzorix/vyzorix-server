import { css } from '@emotion/css';
import { useState } from 'react';
import { Alert, Button, Field, Icon, Input, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useResetPassword } from '@/hooks/auth';
import { AuthShell, AuthSwitch } from './auth-shell';
import { authErrorMessage, useQueryParam } from './auth-utils';

export function ResetPasswordPage() {
  const styles = useStyles2(getStyles);
  const token = useQueryParam('token');
  const reset = useResetPassword();

  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<{ password?: string; confirm?: string }>({});
  const [done, setDone] = useState(false);

  if (!token) {
    return (
      <AuthShell
        title="This reset link is incomplete"
        subtitle="The link is missing its token. Request a new one and open the link from your inbox."
        footer={<AuthSwitch prompt="Need a new link?" href="/forgot-password" label="Reset your password" />}
      >
        <Alert severity="warning" title="Missing reset token">
          Open the reset link from your email, or request a new one.
        </Alert>
        <Button variant="primary" fullWidth onClick={() => window.location.assign('/forgot-password')}>
          Request a new link
        </Button>
      </AuthShell>
    );
  }

  if (done) {
    return (
      <AuthShell
        title="Password updated"
        subtitle="Your new password is ready. Sign in with it to continue."
        footer={<AuthSwitch prompt="Ready?" href="/login" label="Sign in" />}
      >
        <div className={styles.success}>
          <span className={styles.successIcon}>
            <Icon name="check-circle" size="lg" />
          </span>
          <p className={styles.successText}>The reset link has been used and cannot be reused.</p>
          <Button variant="primary" fullWidth onClick={() => window.location.assign('/login')}>
            Go to sign in
          </Button>
        </div>
      </AuthShell>
    );
  }

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    const next: { password?: string; confirm?: string } = {};
    if (password.length < 8) next.password = 'Use at least 8 characters.';
    if (password !== confirm) next.confirm = 'Passwords do not match.';
    setFieldErrors(next);
    if (Object.keys(next).length > 0) return;

    reset.mutate(
      { data: { newPassword: password, token } },
      {
        onSuccess: () => setDone(true),
        onError: (err) =>
          setError(authErrorMessage(err, 'Could not reset the password. Request a new link.')),
      },
    );
  };

  return (
    <AuthShell
      title="Choose a new password"
      subtitle="Use at least 8 characters. The link can only be used once."
      footer={<AuthSwitch prompt="Changed your mind?" href="/login" label="Back to sign in" />}
    >
      <form className={styles.form} onSubmit={submit} noValidate>
        {error ? (
          <Alert severity="error" title="Could not reset the password">
            {error}
          </Alert>
        ) : null}

        <Field label="New password" error={fieldErrors.password} required>
          <Input
            type={showPassword ? 'text' : 'password'}
            name="new-password"
            autoComplete="new-password"
            autoFocus
            value={password}
            onChange={(event) => {
              setPassword(event.target.value);
              if (fieldErrors.password) setFieldErrors((current) => ({ ...current, password: undefined }));
            }}
          />
        </Field>

        <Field label="Confirm new password" error={fieldErrors.confirm} required>
          <Input
            type={showPassword ? 'text' : 'password'}
            name="confirm-password"
            autoComplete="new-password"
            value={confirm}
            onChange={(event) => {
              setConfirm(event.target.value);
              if (fieldErrors.confirm) setFieldErrors((current) => ({ ...current, confirm: undefined }));
            }}
          />
        </Field>

        <label className={styles.showPassword}>
          <input
            type="checkbox"
            checked={showPassword}
            onChange={(event) => setShowPassword(event.target.checked)}
          />
          Show passwords
        </label>

        <Button
          type="submit"
          variant="primary"
          fullWidth
          loading={reset.isPending}
          disabled={!password || !confirm || reset.isPending}
        >
          Update password
        </Button>
      </form>
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  showPassword: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
  }),
  success: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(2),
    textAlign: 'center',
  }),
  successIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 52,
    height: 52,
    borderRadius: '50%',
    background: theme.colors.success.subtleBackground,
    border: `1px solid ${theme.colors.success.border}`,
    color: theme.colors.success.text,
  }),
  successText: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
  }),
});
