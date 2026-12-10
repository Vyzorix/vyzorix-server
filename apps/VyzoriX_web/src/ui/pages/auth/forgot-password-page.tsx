import { css } from '@emotion/css';
import { useState } from 'react';
import { Alert, Button, Field, Icon, Input, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useForgotPassword, useResendPasswordReset } from '@/hooks/auth';
import { AuthShell, AuthSwitch } from './auth-shell';
import { EMAIL_RE, authErrorMessage } from './auth-utils';

export function ForgotPasswordPage() {
  const styles = useStyles2(getStyles);
  const forgot = useForgotPassword();
  const resend = useResendPasswordReset();

  const [email, setEmail] = useState('');
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<string | undefined>();

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    const value = email.trim().toLowerCase();
    if (!EMAIL_RE.test(value)) {
      setFieldError('Enter a valid email address.');
      return;
    }
    setFieldError(undefined);
    forgot.mutate(
      { data: { email: value } },
      {
        onSuccess: () => setSent(true),
        onError: (err) =>
          setError(authErrorMessage(err, 'Could not send the reset link. Please try again.')),
      },
    );
  };

  const resendLink = () => {
    setError(null);
    resend.mutate(
      { data: { email: email.trim().toLowerCase() } },
      {
        onError: (err) =>
          setError(authErrorMessage(err, 'Could not resend the link. Please try again.')),
      },
    );
  };

  return (
    <AuthShell
      title={sent ? 'Check your inbox' : 'Reset your password'}
      subtitle={
        sent
          ? 'If that email has an account, a reset link is on its way. The link expires after a short window.'
          : 'Enter the email for your account and we will send a secure reset link.'
      }
      footer={<AuthSwitch prompt="Remembered your password?" href="/login" label="Sign in" />}
    >
      {error ? (
        <Alert severity="error" title="Could not send the link">
          {error}
        </Alert>
      ) : null}

      {sent ? (
        <div className={styles.success}>
          <span className={styles.successIcon}>
            <Icon name="mail" size="lg" />
          </span>
          <p className={styles.successText}>
            We sent the reset link to <strong>{email.trim().toLowerCase()}</strong>.
          </p>
          <Button
            type="button"
            variant="secondary"
            fullWidth
            loading={resend.isPending}
            onClick={resendLink}
          >
            Resend the link
          </Button>
        </div>
      ) : (
        <form className={styles.form} onSubmit={submit} noValidate>
          <Field label="Email" error={fieldError} required>
            <Input
              type="email"
              name="email"
              autoComplete="email"
              autoFocus
              value={email}
              onChange={(event) => {
                setEmail(event.target.value);
                if (fieldError) setFieldError(undefined);
              }}
            />
          </Field>
          <Button
            type="submit"
            variant="primary"
            fullWidth
            loading={forgot.isPending}
            disabled={!email.trim() || forgot.isPending}
          >
            Send reset link
          </Button>
        </form>
      )}
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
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
    background: theme.colors.primary.subtleBackground,
    border: `1px solid ${theme.colors.primary.border}`,
    color: theme.colors.primary.text,
  }),
  successText: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    overflowWrap: 'anywhere',
    '& strong': { color: theme.colors.text.primary },
  }),
});
