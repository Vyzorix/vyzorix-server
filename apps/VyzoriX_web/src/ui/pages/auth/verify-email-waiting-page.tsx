import { css } from '@emotion/css';
import { useState } from 'react';
import { Alert, Button, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { usePostAuthResendVerification } from '@/generated-rq/auth/auth-session';
import { readPendingInvite } from '@/lib/auth-pending';
import { AuthShell, AuthSwitch } from './auth-shell';
import { authErrorMessage, useQueryParam } from './auth-utils';

export function VerifyEmailWaitingPage() {
  const styles = useStyles2(getStyles);
  const email = useQueryParam('email') ?? '';
  const inviteToken = useQueryParam('invite') ?? readPendingInvite();
  const resend = usePostAuthResendVerification();
  const [resent, setResent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const resendLink = () => {
    if (!email) return;
    setError(null);
    resend.mutate(
      { data: { email } },
      {
        onSuccess: () => setResent(true),
        onError: (err) =>
          setError(authErrorMessage(err, 'Could not resend the verification email.')),
      },
    );
  };

  return (
    <AuthShell
      title="Check your inbox"
      subtitle="We sent a verification link. Open it to finish setting up your account."
      footer={<AuthSwitch prompt="Already verified?" href="/login" label="Sign in" />}
    >
      <div className={styles.stack}>
        <span className={styles.successIcon}>
          <Icon name="mail" size="lg" />
        </span>
        <p className={styles.text}>
          We sent the link to{' '}
          <strong>{email || 'your email address'}</strong>. The link expires after a short
          window; check your spam folder if it does not arrive.
        </p>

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
          <Button
            type="button"
            variant="secondary"
            fullWidth
            loading={resend.isPending}
            disabled={!email || resend.isPending}
            onClick={resendLink}
          >
            Resend verification email
          </Button>
        )}

        <Button variant="primary" fullWidth onClick={() =>
          window.location.assign(
            inviteToken ? `/login?invite=${encodeURIComponent(inviteToken)}` : '/login',
          )
        }
        >
          I have verified — sign in
        </Button>

        {!email ? (
          <p className={styles.note}>
            No email was supplied. <a href="/signup">Create the account again</a> to restart
            verification.
          </p>
        ) : null}
      </div>
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({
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
  text: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    overflowWrap: 'anywhere',
    '& strong': { color: theme.colors.text.primary },
  }),
  note: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
    '& a': { color: theme.colors.text.link, textDecoration: 'underline' },
  }),
});
