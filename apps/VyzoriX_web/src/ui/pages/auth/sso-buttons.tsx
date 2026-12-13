import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useInitiateGitHubLogin, useInitiateGoogleLogin } from '@/hooks/auth';

function callbackUrl(inviteToken?: string, expectedEmail?: string): string {
  const params = new URLSearchParams();
  if (inviteToken) params.set('invite', inviteToken);
  if (expectedEmail) params.set('email', expectedEmail);
  const query = params.toString();
  const base = `${window.location.origin}/auth/callback`;
  return query ? `${base}?${query}` : base;
}

function GoogleMark() {
  return (
    <svg width={22} height={22} viewBox="0 0 24 24" aria-hidden="true">
      <path
        fill="#4285F4"
        d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.75h3.57c2.08-1.92 3.27-4.74 3.27-8.08z"
      />
      <path
        fill="#34A853"
        d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.75c-.99.66-2.26 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23z"
      />
      <path
        fill="#FBBC05"
        d="M5.84 14.09a6.6 6.6 0 0 1 0-4.18V7.07H2.18a11 11 0 0 0 0 9.86l3.66-2.84z"
      />
      <path
        fill="#EA4335"
        d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1A11 11 0 0 0 2.18 7.07l3.66 2.84C6.71 7.31 9.14 5.38 12 5.38z"
      />
    </svg>
  );
}

function GitHubMark() {
  return (
    <svg width={22} height={22} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M12 .5C5.73.5.5 5.73.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.56 0-.28-.01-1.02-.02-2-3.2.7-3.88-1.54-3.88-1.54-.53-1.34-1.29-1.7-1.29-1.7-1.05-.72.08-.71.08-.71 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.23-1.28-5.23-5.7 0-1.26.45-2.29 1.19-3.1-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11.1 11.1 0 0 1 5.8 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.84 1.19 3.1 0 4.43-2.69 5.41-5.25 5.69.41.35.78 1.05.78 2.12 0 1.53-.01 2.76-.01 3.14 0 .31.21.67.8.56A11.51 11.51 0 0 0 23.5 12C23.5 5.73 18.27.5 12 .5z" />
    </svg>
  );
}

export function SsoButtons({
  disabled,
  inviteToken,
  expectedEmail,
  onBeforeRedirect,
  google = true,
  github = true,
}: {
  disabled?: boolean;
  inviteToken?: string;
  expectedEmail?: string;
  onBeforeRedirect?: () => void;
  google?: boolean;
  github?: boolean;
}) {
  const styles = useStyles2(getStyles);
  const initiateGoogle = useInitiateGoogleLogin();
  const initiateGitHub = useInitiateGitHubLogin();

  return (
    <div className={styles.row}>
      {google ? (
        <button
          type="button"
          className={styles.button}
          disabled={disabled}
          onClick={() => {
            onBeforeRedirect?.();
            initiateGoogle(callbackUrl(inviteToken, expectedEmail));
          }}
        >
          <GoogleMark />
          <span>Continue with Google</span>
        </button>
      ) : null}
      {github ? (
        <button
          type="button"
          className={styles.button}
          disabled={disabled}
          onClick={() => {
            onBeforeRedirect?.();
            initiateGitHub(callbackUrl(inviteToken, expectedEmail));
          }}
        >
          <GitHubMark />
          <span>Continue with GitHub</span>
        </button>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1.5),
    '@media (max-width: 440px)': { gridTemplateColumns: '1fr' },
  }),
  button: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1.25),
    minHeight: 48,
    padding: `${theme.spacing(1.25)} ${theme.spacing(1.5)}`,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.md,
    background: `color-mix(in srgb, ${theme.colors.background.primary} 78%, transparent)`,
    color: theme.colors.text.primary,
    fontFamily: theme.typography.fontFamily,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    cursor: 'pointer',
    transition: 'border-color .2s, background .2s',
    '&:hover:not(:disabled)': {
      borderColor: theme.colors.primary.border,
      background: `color-mix(in srgb, ${theme.colors.background.primary} 92%, transparent)`,
    },
    '&:disabled': { opacity: theme.colors.action.disabledOpacity, cursor: 'not-allowed' },
    '& svg': { flexShrink: 0 },
    '& span': { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
  }),
});
