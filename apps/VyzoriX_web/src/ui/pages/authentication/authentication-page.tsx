import { useEffect } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { MfaCard } from '@/ui/pages/profile/mfa/mfa-card';
import { PasskeySection } from '@/ui/pages/profile/passkey-section';
import { ConnectedAccountsSection } from './connected-accounts-section';
import { PasswordSection } from './password-section';
import { SignInActivitySection } from './sign-in-activity-section';

export interface AuthenticationPageProps {
  linked?: string;
  linkError?: string;
  provider?: string;
}

function providerLabel(provider: string | undefined): string {
  if (provider === 'github') return 'GitHub';
  if (provider === 'google') return 'Google';
  return 'The provider';
}

function linkErrorCopy(code: string): { title: string; detail: string } {
  switch (code) {
    case 'email_mismatch':
      return {
        title: 'Email does not match',
        detail:
          'The provider account uses a different email address from this account, so it was not connected.',
      };
    case 'already_linked':
      return {
        title: 'Already linked elsewhere',
        detail: 'That provider account is already connected to a different account.',
      };
    case 'not_configured':
      return {
        title: 'Provider not available',
        detail: 'This deployment has not configured that sign-in provider.',
      };
    case 'domain_not_allowed':
      return {
        title: 'Domain not allowed',
        detail:
          'This deployment only accepts provider accounts from an approved domain or workspace.',
      };
    case 'org_not_member':
      return {
        title: 'Not in an allowed organisation',
        detail: 'Your GitHub account must belong to an organisation this deployment accepts.',
      };
    default:
      return {
        title: 'Could not connect the provider',
        detail: 'Nothing was changed. Try again, or use a different sign-in method.',
      };
  }
}

export function AuthenticationPage({ linked, linkError, provider }: AuthenticationPageProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  useEffect(() => {
    if (!linked && !linkError) return;

    if (linked) {
      notifySuccess(`${providerLabel(linked)} connected`, 'You can now use it to sign in.');
    } else if (linkError) {
      const copy = linkErrorCopy(linkError);
      notifyError(copy.title, copy.detail);
    }

    void navigate({ to: '/app/authentication', search: {}, replace: true });
  }, [linked, linkError, navigate, provider]);

  return (
    <Page title="Authentication" subTitle="How you sign in to your account">
      <div className={styles.stack}>
        <ConnectedAccountsSection />
        <PasswordSection />
        <MfaCard />
        <PasskeySection />
        <SignInActivitySection />

        <p className={styles.footer}>
          Sessions, known browsers and idle timeout live in{' '}
          <Button
            variant="secondary"
            size="sm"
            fill="text"
            onClick={() => void navigate({ to: '/app/profile', search: { tab: 'security' } })}
          >
            Profile → Security
          </Button>
          .
        </p>
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    width: '100%',
    maxWidth: 880,
  }),
  footer: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    flexWrap: 'wrap',
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
});
