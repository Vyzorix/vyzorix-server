import { css } from '@emotion/css';
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  LoadingPlaceholder,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useGetInviteToken,
  usePostInviteTokenAccept,
  usePostInviteTokenReject,
} from '@/generated-rq/invitations/organization-invitations';
import { useLogout } from '@/hooks/auth';
import { useSelectOrganization } from '@/hooks/auth';
import { useAuthStore } from '@/stores';
import { useOnboardingStore } from '@/stores/onboarding-store';
import { createAvatarDataUri } from '@/lib/avatar';
import { writePendingInvite } from '@/lib/auth-pending';
import { completeOnboarding } from '@/lib/onboarding-progress';
import { AuthShell } from '../auth/auth-shell';
import { authErrorMessage } from '../auth/auth-utils';

const NEW_ACCOUNT_WINDOW_MS = 10 * 60 * 1000;

function roleLabel(role: string | undefined): string {
  if (!role) return 'Member';
  return role
    .split('_')
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

export function InvitePage({ token, autoAccept = false }: { token: string; autoAccept?: boolean }) {
  const styles = useStyles2(getStyles);
  const query = useGetInviteToken(token, { query: { retry: false } });
  const accept = usePostInviteTokenAccept();
  const reject = usePostInviteTokenReject();
  const selectOrganization = useSelectOrganization();
  const logout = useLogout();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const userEmail = useAuthStore((s) => s.user?.email);
  const userName = useAuthStore((s) => s.user?.name);
  const userCreatedAt = useAuthStore((s) => s.user?.created_at);
  const userId = useAuthStore((s) => s.user?.id);
  const [error, setError] = useState<string | null>(null);
  const [rejected, setRejected] = useState(false);
  const attempted = useRef(false);

  const invitation = query.data;
  const inviteEmail = invitation?.email?.toLowerCase() ?? '';
  const emailMatches = Boolean(userEmail && inviteEmail && userEmail.toLowerCase() === inviteEmail);
  const pending = invitation?.status === 'pending';
  const canRespond = isAuthenticated && emailMatches && pending;

  const inviterName = invitation?.inviter_name?.trim() || 'An administrator';
  const organization = invitation?.organization_name?.trim() || 'the organisation';
  const role = roleLabel(invitation?.role);

  const isNewAccount = useMemo(() => {
    if (!isAuthenticated) return false;
    if (!userCreatedAt) return true;
    return Date.now() - userCreatedAt < NEW_ACCOUNT_WINDOW_MS;
  }, [isAuthenticated, userCreatedAt]);

  const inviterAvatar = useMemo(
    () =>
      createAvatarDataUri(
        { styleId: 'notionists', seed: invitation?.inviter_name || invitation?.organization_id || 'vyzorix', background: 'transparent' },
        96,
      ),
    [invitation?.inviter_name, invitation?.organization_id],
  );

  useEffect(() => {
    writePendingInvite(token);
  }, [token]);

  const acceptInvite = (destination: 'organisation' | 'onboarding') => {
    setError(null);
    accept.mutate(
      { token },
      {
        onSuccess: async () => {
          const organizationId = invitation?.organization_id;
          if (organizationId) {
            await selectOrganization.mutateAsync({ data: { organization_id: organizationId } }).catch(() => null);
          }

          if (destination === 'onboarding') {
            window.location.assign('/welcome');
            return;
          }

          if (userId) {
            completeOnboarding(userId);
            useOnboardingStore.getState().complete(userId);
          }
          window.location.assign('/app/overview');
        },
        onError: (err) => setError(authErrorMessage(err, 'Could not accept the invitation.')),
      },
    );
  };

  const rejectInvite = () => {
    setError(null);
    reject.mutate(
      { token },
      {
        onSuccess: () => setRejected(true),
        onError: (err) => setError(authErrorMessage(err, 'Could not decline the invitation.')),
      },
    );
  };

  const acceptInviteAuto = () => {
    if (!canRespond || attempted.current || accept.isPending) return;
    attempted.current = true;
    acceptInvite(isNewAccount ? 'onboarding' : 'organisation');
  };

  useEffect(() => {
    if (autoAccept) acceptInviteAuto();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoAccept, canRespond, accept.isPending]);

  const continueAs = (target: 'signup' | 'login') => {
    writePendingInvite(token);
    window.location.assign(`/${target}?invite=${encodeURIComponent(token)}`);
  };

  const signOut = () => {
    logout.mutate(
      {},
      {
        onSettled: () => {
          writePendingInvite(token);
          window.location.assign(`/login?invite=${encodeURIComponent(token)}`);
        },
      },
    );
  };

  if (query.isLoading) {
    return (
      <AuthShell title="Loading the invitation" subtitle="One moment.">
        <LoadingPlaceholder text="Reading the invitation…" />
      </AuthShell>
    );
  }

  if (query.isError || !invitation) {
    return (
      <AuthShell
        title="Invitation not found"
        subtitle="The link may be wrong, expired or already used."
        footer={
          <p className={styles.footer}>
            <a href="/get-started">Back to get started</a>
          </p>
        }
      >
        <Alert severity="error" title="Could not read this invitation">
          Ask the organisation admin for a new invitation.
        </Alert>
      </AuthShell>
    );
  }

  if (rejected) {
    return (
      <AuthShell
        title="Invitation declined"
        subtitle={`You told ${inviterName} you will not be joining ${organization}.`}
        footer={
          <p className={styles.footer}>
            <a href="/app">Go to your organisations</a>
          </p>
        }
      >
        <p className={styles.lead}>
          Nothing else changed: your account is as it was, and an invitation later can put you in
          the organisation whenever you want.
        </p>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title={isNewAccount ? `Welcome to ${organization}` : `Join ${organization}`}
      subtitle={
        isNewAccount
          ? 'One more step: accept the invitation, then choose how you want to start.'
          : `${inviterName} invited you to join as ${role}.`
      }
      footer={
        <p className={styles.footer}>
          <a href="/app">Your organisations</a>
        </p>
      }
    >
      <div className={styles.inviter}>
        <img src={inviterAvatar} alt="" aria-hidden className={styles.avatar} width={56} height={56} />
        <div className={styles.inviterCopy}>
          <span className={styles.inviterName}>{inviterName}</span>
          <span className={styles.inviterDetail}>
            invited you to <strong>{organization}</strong>
          </span>
        </div>
        <Tag name={role} />
      </div>

      <div className={styles.card}>
        <div className={styles.row}>
          <span className={styles.label}>Organisation</span>
          <span className={styles.value}>{organization}</span>
        </div>
        <div className={styles.row}>
          <span className={styles.label}>Your role</span>
          <span className={styles.value}>{role}</span>
        </div>
        <div className={styles.row}>
          <span className={styles.label}>Invitation for</span>
          <span className={styles.value}>{invitation.email}</span>
        </div>
        <div className={styles.row}>
          <span className={styles.label}>Status</span>
          <span className={styles.value}>{invitation.status || 'pending'}</span>
        </div>
      </div>

      {error ? (
        <Alert severity="error" title="Could not complete the invitation">
          {error}
        </Alert>
      ) : null}

      {!pending ? (
        <Alert severity="warning" title="This invitation is no longer pending">
          It may have been accepted, rejected or expired. Ask an admin for a new invitation.
        </Alert>
      ) : null}

      {pending && !isAuthenticated ? (
        <>
          <p className={styles.lead}>
            You need an account before you can join <strong>{organization}</strong>. Create one with{' '}
            <strong>{invitation.email}</strong>, or sign in if you already have it — we will bring you
            straight back here.
          </p>
          <Button variant="primary" fullWidth onClick={() => continueAs('signup')}>
            Create an account
          </Button>
          <Button variant="secondary" fullWidth onClick={() => continueAs('login')}>
            Sign in
          </Button>
        </>
      ) : null}

      {pending && isAuthenticated && !emailMatches ? (
        <>
          <Alert severity="warning" title="This invitation is for a different email">
            It is for <strong>{invitation.email}</strong>, but you are signed in as{' '}
            <strong>{userEmail}</strong>. Sign out and use the invited address.
          </Alert>
          <Button variant="primary" fullWidth loading={logout.isPending} onClick={signOut}>
            Sign out and continue
          </Button>
        </>
      ) : null}

      {canRespond && isNewAccount ? (
        <>
          <p className={styles.lead}>
            You are signed in as <strong>{userName ?? userEmail}</strong>. Accept and pick how to
            start — the console will be ready either way.
          </p>
          <Button
            variant="primary"
            fullWidth
            loading={accept.isPending}
            onClick={() => acceptInvite('organisation')}
          >
            Accept and open {organization}
          </Button>
          <Button
            variant="secondary"
            fullWidth
            loading={accept.isPending}
            onClick={() => acceptInvite('onboarding')}
          >
            Accept and take the onboarding tour
          </Button>
          <Button
            variant="secondary"
            fill="text"
            fullWidth
            loading={reject.isPending}
            onClick={rejectInvite}
          >
            Decline the invitation
          </Button>
        </>
      ) : null}

      {canRespond && !isNewAccount ? (
        <>
          <p className={styles.lead}>
            {inviterName} will be told you joined. You can leave the organisation at any time from
            the organisation menu.
          </p>
          <Button
            variant="primary"
            fullWidth
            loading={accept.isPending}
            onClick={() => acceptInvite('organisation')}
          >
            Join {organization}
          </Button>
          <Button
            variant="secondary"
            fill="text"
            fullWidth
            loading={reject.isPending}
            onClick={rejectInvite}
          >
            Decline the invitation
          </Button>
        </>
      ) : null}
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  inviter: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.medium}`,
    background: `color-mix(in srgb, ${theme.colors.background.primary} 82%, transparent)`,
    backdropFilter: 'blur(12px)',
  }),
  avatar: css({
    width: 56,
    height: 56,
    flexShrink: 0,
    borderRadius: theme.shape.radius.pill,
    background: theme.colors.background.secondary,
    userSelect: 'none',
  }),
  inviterCopy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flexGrow: 1 }),
  inviterName: css({
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  inviterDetail: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '& strong': { color: theme.colors.text.primary },
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    background: `color-mix(in srgb, ${theme.colors.background.primary} 82%, transparent)`,
    backdropFilter: 'blur(12px)',
  }),
  row: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    fontSize: theme.typography.sm.fontSize,
  }),
  label: css({ color: theme.colors.text.secondary }),
  value: css({
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightMedium,
    overflowWrap: 'anywhere',
  }),
  lead: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
    '& strong': { color: theme.colors.text.primary },
  }),
  footer: css({
    margin: 0,
    textAlign: 'center',
    fontSize: theme.typography.sm.fontSize,
    '& a': { color: theme.colors.text.link, textDecoration: 'none' },
    '& a:hover': { textDecoration: 'underline' },
  }),
});
