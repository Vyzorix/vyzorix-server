import { css } from '@emotion/css';
import { useState } from 'react';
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
import { useGetAuthVerifyEmail, usePostAuthResendVerification } from '@/generated-rq/auth/auth-session';
import { AuthShell, AuthSwitch } from './auth-shell';
import { EMAIL_RE, authErrorMessage, useQueryParam } from './auth-utils';

export function VerifyEmailPage() {
  const styles = useStyles2(getStyles);
  const token = useQueryParam('token');
  const verify = useGetAuthVerifyEmail(
    { token: token ?? '' },
    {
      query: {
        enabled: Boolean(token),
        retry: false,
        staleTime: Infinity,
        refetchOnWindowFocus: false,
      },
    },
  );
  const resend = usePostAuthResendVerification();

  const [email, setEmail] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [resent, setResent] = useState(false);

  if (!token) {
    return (
      <AuthShell
        title="Verification link missing"
        subtitle="Open the link from your verification email, or request a new one from the sign-in page."
        footer={<AuthSwitch prompt="Ready to sign in?" href="/login" label="Go to sign in" />}
      >
        <Alert severity="warning" title="No token in this link">
          The address is missing its verification token.
        </Alert>
      </AuthShell>
    );
  }

  if (verify.isLoading) {
    return (
      <AuthShell title="Verifying your email" subtitle="One moment while we check the link.">
        <LoadingPlaceholder text="Verifying the link…" />
      </AuthShell>
    );
  }

  if (verify.isError) {
    const submitResend = (event: React.FormEvent) => {
      event.preventDefault();
      setError(null);
      const value = email.trim().toLowerCase();
      if (!EMAIL_RE.test(value)) {
        setFieldError('Enter a valid email address.');
        return;
      }
      setFieldError(undefined);
      resend.mutate(
        { data: { email: value } },
        {
          onSuccess: () => setResent(true),
          onError: (err) =>
            setError(authErrorMessage(err, 'Could not resend the verification email.')),
        },
      );
    };

    return (
      <AuthShell
        title="This link is invalid or expired"
        subtitle="Request a fresh verification link and open it from your inbox."
        footer={<AuthSwitch prompt="Already verified?" href="/login" label="Sign in" />}
      >
        {error ? (
          <Alert severity="error" title="Could not resend the link">
            {error}
          </Alert>
        ) : null}
        {resent ? (
          <Alert severity="success" title="Verification email sent">
            If that email exists, a new verification link is on its way.
          </Alert>
        ) : (
          <form className={styles.form} onSubmit={submitResend} noValidate>
            <Field label="Email" error={fieldError} required>
              <Input
                type="email"
                name="email"
                autoComplete="email"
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
              loading={resend.isPending}
              disabled={!email.trim() || resend.isPending}
            >
              Resend verification email
            </Button>
          </form>
        )}
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title="Email verified"
      subtitle="Your account is ready. Sign in to open the console."
      footer={<AuthSwitch prompt="Need to use another account?" href="/login" label="Sign in" />}
    >
      <div className={styles.success}>
        <span className={styles.successIcon}>
          <Icon name="check-circle" size="lg" />
        </span>
        {verify.data?.email ? (
          <p className={styles.successText}>
            <strong>{verify.data.email}</strong> is verified.
          </p>
        ) : null}
        <Button variant="primary" fullWidth onClick={() => window.location.assign('/login')}>
          Sign in
        </Button>
      </div>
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
    background: theme.colors.success.subtleBackground,
    border: `1px solid ${theme.colors.success.border}`,
    color: theme.colors.success.text,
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
