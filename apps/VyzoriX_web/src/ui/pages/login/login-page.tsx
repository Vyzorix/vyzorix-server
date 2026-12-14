import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Alert,
  Button,
  Field,
  Input,
  useBranding,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { parseApiError } from '@/lib/error';
import { useAuthMethods, useLogin, useMfaVerify } from '@/hooks/auth';
import { useAcceptConsent } from '@/hooks/legal';
import { useOIDCStatus } from '@/hooks/organization';
import { isPasskeyCancelled, isWebAuthnSupported, signInWithPasskey } from '@/hooks/security/use-webauthn';
import { useAuthStore } from '@/stores';
import { clearPendingConsents, readPendingConsents, readPendingInvite, writePendingInvite } from '@/lib/auth-pending';
import { afterAuthDestination, type AfterAuthDestination } from '@/hooks/onboarding';
import { useGetInviteToken } from '@/generated-rq/invitations/organization-invitations';
import { AuthShell } from '@/ui/pages/auth/auth-shell';
import { SsoButtons } from '@/ui/pages/auth/sso-buttons';
import { useQueryParam } from '@/ui/pages/auth/auth-utils';

function errorMessage(error: unknown): string {
  const parsed = parseApiError(error);
  return parsed.message || 'Could not sign you in. Please try again.';
}

export function LoginPage() {
  const styles = useStyles2(getStyles);
  const branding = useBranding();
  const login = useLogin();
  const methods = useAuthMethods();
  const navigate = useNavigate();
  const acceptConsent = useAcceptConsent();
  const inviteToken = useQueryParam('invite') ?? readPendingInvite();
  const invitation = useGetInviteToken(inviteToken ?? '', {
    query: { enabled: Boolean(inviteToken), retry: false },
  });
  const mfaChallenge = useAuthStore((s) => s.mfaChallenge);
  const setMfaChallenge = useAuthStore((s) => s.setMfaChallenge);
  const status = useAuthStore((s) => s.status);
  const mfaToken = useQueryParam('mfa_challenge');
  const mfaEmail = useQueryParam('mfa_email') ?? '';
  const mfaName = useQueryParam('mfa_name') ?? '';
  const mfaExpires = Number(useQueryParam('mfa_expires') ?? 0);

  useEffect(() => {
    if (!mfaToken) return;
    setMfaChallenge({
      userId: '',
      email: mfaEmail,
      name: mfaName,
      mfaEnabled: true,
      token: mfaToken,
      expiresAt: mfaExpires,
    });
  }, [mfaToken, mfaEmail, mfaName, mfaExpires, setMfaChallenge]);

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [passkeyBusy, setPasskeyBusy] = useState(false);
  const [ssoOrgId, setSsoOrgId] = useState('');
  const [ssoLookup, setSsoLookup] = useState('');
  const [ssoError] = useState(() => {
    if (typeof window === 'undefined') return null;

    return new URLSearchParams(window.location.search).get('sso_error');
  });

  const passwordEnabled = methods.data?.password ?? true;
  const passkeyEnabled = (methods.data?.passkey ?? true) && isWebAuthnSupported();
  const githubEnabled = methods.data?.github ?? false;
  const googleEnabled = methods.data?.google ?? false;

  useEffect(() => {
    const timer = window.setTimeout(() => setSsoLookup(ssoOrgId.trim()), 350);

    return () => window.clearTimeout(timer);
  }, [ssoOrgId]);

  useEffect(() => {
    if (invitation.data?.email) setEmail(invitation.data.email);
  }, [invitation.data?.email]);

  const ssoStatus = useOIDCStatus(ssoLookup, true);

  const completeLogin = async (): Promise<AfterAuthDestination | null> => {
    const pending = readPendingConsents();
    if (pending.length > 0) {
      for (const consent of pending) {
        try {
          await acceptConsent.mutateAsync({ kind: consent.kind as never, version: consent.version });
        } catch {}
      }
      clearPendingConsents();
    }

    const token = inviteToken ?? readPendingInvite();
    if (token) {
      writePendingInvite(token);
      window.location.assign(`/invite/${encodeURIComponent(token)}`);
      return null;
    }

    return afterAuthDestination();
  };

  const onSso = () => {
    const organizationId = ssoOrgId.trim();
    if (!organizationId) return;
    const base = ((import.meta.env.VITE_API_URL as string | undefined) || '/api').replace(/\/$/, '');
    window.location.assign(`${base}/v1/auth/sso/${encodeURIComponent(organizationId)}/start`);
  };

  const onPasskey = async () => {
    setError(null);
    setPasskeyBusy(true);
    try {
      await signInWithPasskey();
      const destination = await completeLogin();
      if (destination) window.location.assign(destination);
    } catch (err) {
      if (!isPasskeyCancelled(err)) setError(errorMessage(err));
    } finally {
      setPasskeyBusy(false);
    }
  };

  const onSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);

    login.mutate(
      { data: { email: email.trim(), password } },
      {
        onSuccess: async (result) => {
          if (result?.error === 'account_locked') {
            setError(result.message || 'Account temporarily locked. Try again later.');
            return;
          }

          if (result?.requires_mfa) return;
          const destination = await completeLogin();
          if (destination) void navigate({ to: destination });
        },
        onError: (err) => setError(errorMessage(err)),
      },
    );
  };

  return (
    <AuthShell
      title={mfaChallenge ? 'Verify it is you' : branding.loginTitle}
      subtitle={
        mfaChallenge
          ? `Enter the 6-digit code for ${mfaChallenge.email || email}. This browser is remembered for 30 days after a successful code.`
          : branding.loginSubtitle
      }
      footer={
        <p className={styles.footerText}>
          New to Vyzorix? <a href="/signup">Create an account</a>
        </p>
      }
    >
        {mfaChallenge ? (
          <MfaStep
            token={mfaChallenge.token}
            onVerified={async () => {
              const destination = await completeLogin();
              if (destination) void navigate({ to: destination });
            }}
          />
        ) : (
          <div className={styles.form}>
            {invitation.data ? (
              <Alert
                severity="info"
                title={`You're invited to ${invitation.data.organization_name || 'an organisation'}`}
              >
                Sign in as <strong>{invitation.data.email}</strong> to accept the invitation.
              </Alert>
            ) : null}
            {error ? (
              <Alert severity="error" title="Sign-in failed">
                {error}
              </Alert>
            ) : null}
            {ssoError ? (
              <Alert severity="error" title="SSO sign-in failed">
                {ssoError}
              </Alert>
            ) : null}

            {githubEnabled || googleEnabled ? (
              <>
                <SsoButtons
                  google={googleEnabled}
                  github={githubEnabled}
                  inviteToken={inviteToken ?? undefined}
                  expectedEmail={invitation.data?.email}
                />
                <div className={styles.divider}>
                  <span>or</span>
                </div>
              </>
            ) : null}

            {passwordEnabled ? (
              <form className={styles.form} onSubmit={onSubmit} noValidate>
                <Field
                  label="Email"
                  description={invitation.data?.email ? 'This is the address on the invitation.' : undefined}
                >
                  <Input
                    type="email"
                    name="email"
                    autoComplete="username"
                    autoFocus
                    required
                    readOnly={Boolean(invitation.data?.email)}
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                  />
                </Field>

                <Field label="Password">
                  <Input
                    type={showPassword ? 'text' : 'password'}
                    name="password"
                    autoComplete="current-password"
                    required
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                  />
                </Field>

                <div className={styles.passwordRow}>
                  <label className={styles.showPassword}>
                    <input
                      type="checkbox"
                      checked={showPassword}
                      onChange={(event) => setShowPassword(event.target.checked)}
                    />
                    Show password
                  </label>
                  <a href="/forgot-password" className={styles.forgotLink}>
                    Forgot password?
                  </a>
                </div>

                <Button
                  type="submit"
                  variant="primary"
                  fullWidth
                  loading={login.isPending || status === 'locked'}
                  disabled={!email.trim() || !password || login.isPending}
                >
                  Sign in
                </Button>
              </form>
            ) : (
              <p className={styles.subtitle}>
                Password sign-in is turned off for this deployment. Use a passkey to sign in.
              </p>
            )}

            {passkeyEnabled ? (
              <>
                {passwordEnabled ? (
                  <div className={styles.divider}>
                    <span>or</span>
                  </div>
                ) : null}
                <Button
                  type="button"
                  variant="secondary"
                  fullWidth
                  loading={passkeyBusy}
                  onClick={() => void onPasskey()}
                >
                  Sign in with a passkey
                </Button>
              </>
            ) : null}

            <div className={styles.divider}>
              <span>or</span>
            </div>
            <Field
              label="Organisation SSO"
              description="Enter the organisation ID an administrator gave you."
            >
              <div className={styles.ssoRow}>
                <Input
                  value={ssoOrgId}
                  onChange={(event) => setSsoOrgId(event.target.value)}
                  placeholder="Organisation ID"
                  aria-label="Organisation ID for SSO"
                />
                <Button
                  type="button"
                  variant="secondary"
                  onClick={onSso}
                  disabled={!ssoOrgId.trim() || ssoStatus.data?.enabled === false}
                >
                  {ssoStatus.data?.button_label || 'Continue with SSO'}
                </Button>
              </div>
              {ssoStatus.data && !ssoStatus.data.enabled ? (
                <span className={styles.ssoHint}>SSO is not enabled for that organisation.</span>
              ) : null}
            </Field>
          </div>
        )}

        <p className={styles.legal}>
          <a href="/legal">Terms &amp; privacy</a>
        </p>
    </AuthShell>
  );
}

function MfaStep({
  token,
  onVerified,
}: {
  token: string;
  onVerified: () => void | Promise<void>;
}) {
  const styles = useStyles2(getStyles);
  const verify = useMfaVerify();
  const setMfaChallenge = useAuthStore((s) => s.setMfaChallenge);
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);

  const onSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    verify.mutate(
      { data: { challenge_token: token, code } as never },
      {
        onSuccess: () => {
          void Promise.resolve(onVerified());
        },
        onError: (err) => setError(errorMessage(err)),
      },
    );
  };

  return (
    <form className={styles.form} onSubmit={onSubmit} noValidate>
      {error ? (
        <Alert severity="error" title="Verification failed">
          {error}
        </Alert>
      ) : null}
      <Field label="Authentication code">
        <Input
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          autoFocus
          value={code}
          onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
        />
      </Field>
      <Button type="submit" variant="primary" fullWidth loading={verify.isPending} disabled={code.length !== 6}>
        Verify
      </Button>
      <Button type="button" variant="secondary" fill="text" fullWidth onClick={() => setMfaChallenge(null)}>
        Back
      </Button>
    </form>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    minHeight: '100vh',
    padding: theme.spacing(2),
    background: theme.colors.background.canvas,
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(3),
    width: '100%',
    maxWidth: 400,
    padding: theme.spacing(4),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    boxShadow: theme.shadows.z2,
  }),
  brand: css({ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: theme.spacing(1), textAlign: 'center' }),
  title: css({ margin: 0, fontSize: theme.typography.h4.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  subtitle: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  showPassword: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
  }),
  passwordRow: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
  }),
  forgotLink: css({
    color: theme.colors.text.link,
    fontSize: theme.typography.sm.fontSize,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
  divider: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    '&::before, &::after': {
      content: '""',
      flex: 1,
      borderTop: `1px solid ${theme.colors.border.weak}`,
    },
  }),
  legal: css({
    margin: 0,
    textAlign: 'center',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '& a': { color: 'inherit', textDecoration: 'underline' },
  }),
  footerText: css({
    margin: 0,
    textAlign: 'center',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    '& a': { color: theme.colors.text.link, fontWeight: theme.typography.fontWeightMedium, textDecoration: 'none' },
    '& a:hover': { textDecoration: 'underline' },
  }),
  ssoRow: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center' }),
  ssoHint: css({ color: theme.colors.warning.text, fontSize: theme.typography.sm.fontSize }),
});
