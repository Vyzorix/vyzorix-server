import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import { Alert, Button, Field, Input, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useRegister } from '@/hooks/auth';
import { usePublicLegalDocuments } from '@/hooks/legal';
import { useGetInviteToken } from '@/generated-rq/invitations/organization-invitations';
import {
  readPendingInvite,
  writePendingConsents,
  writePendingInvite,
  type PendingConsent,
} from '@/lib/auth-pending';
import { AuthShell, AuthSwitch } from './auth-shell';
import { SsoButtons } from './sso-buttons';
import { EMAIL_RE, authErrorMessage, useQueryParam } from './auth-utils';

interface FieldErrors {
  name?: string;
  email?: string;
  password?: string;
  confirm?: string;
  terms?: string;
}

export function SignUpPage() {
  const styles = useStyles2(getStyles);
  const register = useRegister();
  const legal = usePublicLegalDocuments();
  const inviteToken = useQueryParam('invite') ?? readPendingInvite();
  const invitation = useGetInviteToken(inviteToken ?? '', {
    query: { enabled: Boolean(inviteToken), retry: false },
  });

  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [accepted, setAccepted] = useState<Record<string, boolean>>({});
  const [showPassword, setShowPassword] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [error, setError] = useState<string | null>(null);

  const documents = [...(legal.data?.documents ?? [])].sort(
    (a, b) =>
      ['terms', 'privacy', 'cookies', 'security'].indexOf(a.kind) -
      ['terms', 'privacy', 'cookies', 'security'].indexOf(b.kind),
  );
  const legalUnavailable = legal.isLoading || legal.isError;
  const allAccepted = documents.length === 0 || documents.every((doc) => accepted[doc.kind] === true);
  const lockedEmail = Boolean(invitation.data?.email);

  useEffect(() => {
    if (invitation.data?.email) setEmail(invitation.data.email);
  }, [invitation.data?.email]);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);

    const nameValue = name.trim();
    const emailValue = email.trim().toLowerCase();
    const consents: PendingConsent[] = documents
      .filter((doc) => accepted[doc.kind])
      .map((doc) => ({ kind: doc.kind, version: doc.version }));

    const next: FieldErrors = {};
    if (nameValue.length < 2) next.name = 'Enter your full name.';
    if (!EMAIL_RE.test(emailValue)) next.email = 'Enter a valid email address.';
    if (password.length < 8) next.password = 'Use at least 8 characters.';
    if (password !== confirm) next.confirm = 'Passwords do not match.';
    if (documents.length > 0 && !allAccepted) {
      next.terms = 'Accept every published document to continue.';
    }
    setErrors(next);
    if (Object.keys(next).length > 0 || legalUnavailable) return;

    register.mutate(
      { data: { name: nameValue, email: emailValue, password } },
      {
        onSuccess: (result) => {
          const target = result?.email || emailValue;
          writePendingConsents(consents);
          if (inviteToken) writePendingInvite(inviteToken);
          const inviteParam = inviteToken ? `&invite=${encodeURIComponent(inviteToken)}` : '';
          window.location.assign(
            `/verify-email/waiting?email=${encodeURIComponent(target)}${inviteParam}`,
          );
        },
        onError: (err) =>
          setError(authErrorMessage(err, 'Could not create your account. Please try again.')),
      },
    );
  };

  return (
    <AuthShell
      title="Create your account"
      subtitle="One account for the phones you already own. We will send a verification link before you can sign in."
      footer={<AuthSwitch prompt="Already have an account?" href={inviteToken ? `/login?invite=${encodeURIComponent(inviteToken)}` : '/login'} label="Sign in" />}
    >
      {invitation.data ? (
        <Alert severity="info" title={`You need an account to join ${invitation.data.organization_name || 'this organisation'}`}>
          You were invited as {invitation.data.role || 'a member'}. Create the account with{' '}
          <strong>{invitation.data.email}</strong> — after you verify it and sign in, we will take
          you straight back to the invitation so you can accept it.
        </Alert>
      ) : null}

      <SsoButtons
        disabled={register.isPending}
        inviteToken={inviteToken ?? undefined}
        expectedEmail={email.trim() || invitation.data?.email || undefined}
      />
      <div className={styles.divider}>
        <span>or continue with email</span>
      </div>

      <form className={styles.form} onSubmit={submit} noValidate>
        {error ? (
          <Alert severity="error" title="Could not create the account">
            {error}
          </Alert>
        ) : null}

        <Field label="Full name" error={errors.name} required>
          <Input
            type="text"
            name="name"
            autoComplete="name"
            autoFocus
            value={name}
            onChange={(event) => {
              setName(event.target.value);
              if (errors.name) setErrors((current) => ({ ...current, name: undefined }));
            }}
          />
        </Field>

        <Field
          label="Email"
          description={lockedEmail ? 'This is the address on the invitation.' : undefined}
          error={errors.email}
          required
        >
          <Input
            type="email"
            name="email"
            autoComplete="email"
            value={email}
            readOnly={lockedEmail}
            onChange={(event) => {
              setEmail(event.target.value);
              if (errors.email) setErrors((current) => ({ ...current, email: undefined }));
            }}
          />
        </Field>

        <Field label="Password" description="At least 8 characters." error={errors.password} required>
          <Input
            type={showPassword ? 'text' : 'password'}
            name="new-password"
            autoComplete="new-password"
            value={password}
            onChange={(event) => {
              setPassword(event.target.value);
              if (errors.password) setErrors((current) => ({ ...current, password: undefined }));
            }}
          />
        </Field>

        <Field label="Confirm password" error={errors.confirm} required>
          <Input
            type={showPassword ? 'text' : 'password'}
            name="confirm-password"
            autoComplete="new-password"
            value={confirm}
            onChange={(event) => {
              setConfirm(event.target.value);
              if (errors.confirm) setErrors((current) => ({ ...current, confirm: undefined }));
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

        <div className={styles.docs}>
          <span className={styles.docsTitle}>Legal documents</span>
          {legal.isLoading ? <span className={styles.hint}>Loading the current documents…</span> : null}
          {legal.isError ? (
            <span className={styles.hint}>
              Could not load the legal documents. Check the connection and try again.
            </span>
          ) : null}
          {!legalUnavailable && documents.length === 0 ? (
            <span className={styles.hint}>No legal documents are published for this deployment.</span>
          ) : null}
          {documents.map((doc) => (
            <label key={doc.kind} className={styles.agree}>
              <input
                type="checkbox"
                checked={accepted[doc.kind] === true}
                onChange={(event) => {
                  setAccepted((current) => ({ ...current, [doc.kind]: event.target.checked }));
                  if (errors.terms) setErrors((current) => ({ ...current, terms: undefined }));
                }}
              />
              <span>
                I have read and agree to{' '}
                <a href={`/legal/${doc.kind}`} target="_blank" rel="noreferrer">
                  {doc.title}
                </a>{' '}
                (version {doc.version}).
              </span>
            </label>
          ))}
          {errors.terms ? (
            <span className={styles.fieldError} role="alert">
              {errors.terms}
            </span>
          ) : null}
        </div>

        <Button
          type="submit"
          variant="primary"
          fullWidth
          loading={register.isPending}
          disabled={
            !name.trim() ||
            !email.trim() ||
            !password ||
            !confirm ||
            !allAccepted ||
            legalUnavailable ||
            register.isPending
          }
        >
          Create account
        </Button>
      </form>
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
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
  showPassword: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    cursor: 'pointer',
  }),
  docs: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  docsTitle: css({
    fontFamily: theme.typography.fontFamily,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  hint: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize, lineHeight: 1.5 }),
  agree: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
    cursor: 'pointer',
    '& input': { marginTop: 2, accentColor: theme.colors.primary.main },
    '& a': { color: theme.colors.text.link, textDecoration: 'underline' },
  }),
  fieldError: css({
    marginTop: -theme.spacing(1),
    color: theme.colors.error.text,
    fontSize: theme.typography.sm.fontSize,
  }),
});
