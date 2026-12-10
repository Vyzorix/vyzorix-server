import { useEffect, useState } from 'react';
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
  const [error, setError] = useState<string | null>(null);
  const success = !callback.isLoading && callback.result?.success === true;
  const mismatch = Boolean(success && expectedEmail && userEmail && expectedEmail !== userEmail);

  useEffect(() => {
    if (!success || mismatch) return;

    if (expectedEmail) {
      if (!userEmail) {
        setError('Could not confirm the signed-in email. Sign in again with the provider.');
        return;
      }
      if (expectedEmail !== userEmail) return;
      setError(null);
    }

    if (inviteToken) {
      writePendingInvite(inviteToken);
      window.location.assign(`/invite/${encodeURIComponent(inviteToken)}`);
      return;
    }
    void afterAuthDestination().then((destination) => window.location.assign(destination));
  }, [success, mismatch, expectedEmail, userEmail, inviteToken]);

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

  if (callback.isLoading) {
    return (
      <AuthShell title="Signing you in" subtitle="Finishing the provider sign-in and preparing your session.">
        <LoadingPlaceholder text="Checking the session…" />
      </AuthShell>
    );
  }

  if (mismatch || error) {
    return (
      <AuthShell
        title="Use the matching account"
        subtitle="The provider signed in with a different email address."
        footer={<AuthSwitch prompt="Need another way in?" href="/login" label="Back to sign in" />}
      >
        <Alert severity="error" title="Email does not match">
          {error ||
            `This sign-in is for ${expectedEmail}, but the provider signed in as ${userEmail}. Sign out and use the right account.`}
        </Alert>
        <Button variant="primary" fullWidth loading={logout.isPending} onClick={signOut}>
          Sign out and try again
        </Button>
      </AuthShell>
    );
  }

  if (success) {
    return (
      <AuthShell title="Signed in" subtitle="Opening the console.">
        <LoadingPlaceholder text="Opening the console…" />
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
