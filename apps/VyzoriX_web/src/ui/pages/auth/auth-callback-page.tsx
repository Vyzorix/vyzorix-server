import { useEffect, useRef, useState } from 'react';
import { Alert, Button, LoadingPlaceholder } from '@vyzorix/ui';
import { useAuthCallback, useLogout } from '@/hooks/auth';
import { useAuthStore } from '@/stores';
import { readPendingInvite, writePendingInvite } from '@/lib/auth-pending';
import { afterAuthDestination } from '@/hooks/onboarding';
import { AuthShell, AuthSwitch } from './auth-shell';
import { useQueryParam } from './auth-utils';

export function AuthCallbackPage() {
  const callback = useAuthCallback();
  const logout = useLogout();
  const inviteToken = useQueryParam('invite') ?? readPendingInvite();
  const expectedEmail = (useQueryParam('email') ?? '').toLowerCase() || undefined;
  const userEmail = useAuthStore((s) => s.user?.email)?.toLowerCase();
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const sessionChecked = useAuthStore((s) => s.sessionChecked);
  const [verificationError, setVerificationError] = useState<string | null>(null);
  const redirected = useRef(false);

  const hasSession = callback.hasSession || isAuthenticated;
  const verifying = callback.isLoading || (!hasSession && !sessionChecked);
  const mismatch = Boolean(hasSession && expectedEmail && userEmail && expectedEmail !== userEmail);

  useEffect(() => {
    if (verifying || !hasSession || mismatch || redirected.current) return;

    if (expectedEmail && !userEmail) {
      setVerificationError('Could not confirm the signed-in email. Sign in again with the provider.');
      return;
    }
    if (expectedEmail && userEmail && expectedEmail !== userEmail) return;

    redirected.current = true;

    if (inviteToken) {
      writePendingInvite(inviteToken);
      window.location.assign(`/invite/${encodeURIComponent(inviteToken)}`);
      return;
    }

    void afterAuthDestination()
      .then((destination) => window.location.assign(destination))
      .catch((err) => {
        redirected.current = false;
        setVerificationError(
          err instanceof Error ? err.message : 'Could not finish signing you in.',
        );
      });
  }, [verifying, hasSession, mismatch, expectedEmail, userEmail, inviteToken]);

  const signOut = () => {
    logout.mutate(
      {},
      {
        onSettled: () => {
          window.location.assign(
            inviteToken ? `/login?invite=${encodeURIComponent(inviteToken)}` : '/login',
          );
        },
      },
    );
  };

  if (verifying) {
    return (
      <AuthShell
        title="Signing you in"
        subtitle="Finishing the provider sign-in and preparing your session."
      >
        <LoadingPlaceholder text="Checking the session…" />
      </AuthShell>
    );
  }

  if (mismatch) {
    return (
      <AuthShell
        title="Use the matching account"
        subtitle="The provider signed in with a different email address."
        footer={<AuthSwitch prompt="Need another way in?" href="/login" label="Back to sign in" />}
      >
        <Alert severity="error" title="Email does not match">
          {`This sign-in is for ${expectedEmail}, but the provider signed in as ${userEmail}. Sign out and use the right account.`}
        </Alert>
        <Button variant="primary" fullWidth loading={logout.isPending} onClick={signOut}>
          Sign out and try again
        </Button>
      </AuthShell>
    );
  }

  if (verificationError) {
    return (
      <AuthShell
        title="Could not finish signing you in"
        subtitle="The session is valid but the console could not be opened."
        footer={<AuthSwitch prompt="Need another way in?" href="/login" label="Back to sign in" />}
      >
        <Alert severity="error" title="Sign-in could not complete">
          {verificationError}
        </Alert>
        <Button variant="primary" fullWidth onClick={() => window.location.assign('/login')}>
          Try again
        </Button>
      </AuthShell>
    );
  }

  if (hasSession) {
    return (
      <AuthShell title="Signed in" subtitle="Opening the console.">
        <LoadingPlaceholder text="Opening the console…" />
      </AuthShell>
    );
  }

  if (callback.result?.error === 'browser_blocked') {
    return (
      <AuthShell
        title="This browser is blocked"
        subtitle="Sign-in was refused because this browser is blocked for this account."
        footer={<AuthSwitch prompt="Need another way in?" href="/login" label="Back to sign in" />}
      >
        <Alert severity="error" title="This browser is blocked">
          {callback.error ||
            'This browser is blocked for this account. Unblock it from a browser you are already signed in on, or ask an administrator.'}
        </Alert>
        <p style={{ opacity: 0.85 }}>
          To unblock it, sign in on a device you already trust, open Settings → Known browsers, and
          choose Unblock for this browser. An administrator can also unblock it for you.
        </p>
        <Button variant="primary" fullWidth onClick={() => window.location.assign('/login')}>
          Back to sign in
        </Button>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title="Could not sign you in"
      subtitle="The provider sign-in did not complete. Try again, or use another sign-in method."
      footer={<AuthSwitch prompt="Need another way in?" href="/login" label="Back to sign in" />}
    >
      <Alert severity="error" title="Provider sign-in failed">
        {callback.error || 'The provider did not return a valid session.'}
      </Alert>
      <Button variant="primary" fullWidth onClick={() => window.location.assign('/login')}>
        Try again
      </Button>
    </AuthShell>
  );
}
