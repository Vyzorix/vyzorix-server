import { css } from '@emotion/css';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { AuthShell } from './auth-shell';

export function GetStartedPage() {
  const styles = useStyles2(getStyles);

  return (
    <AuthShell
      title="Get started with Vyzorix"
      subtitle="Create an account to enrol your first phone, or sign in to the estate you already have."
    >
      <div className={styles.options}>
        <a href="/signup" className={styles.option}>
          <span className={styles.optionIcon}>
            <Icon name="user-plus" size="xl" />
          </span>
          <span className={styles.optionBody}>
            <span className={styles.optionTitle}>Create an account</span>
            <span className={styles.optionDetail}>
              Start a new estate. We will send a verification link before you sign in.
            </span>
          </span>
          <Icon name="arrow-right" size="md" className={styles.optionArrow} />
        </a>

        <a href="/login" className={styles.option}>
          <span className={styles.optionIcon}>
            <Icon name="log-in" size="xl" />
          </span>
          <span className={styles.optionBody}>
            <span className={styles.optionTitle}>Sign in</span>
            <span className={styles.optionDetail}>
              Continue to an existing account, with a password, passkey or SSO.
            </span>
          </span>
          <Icon name="arrow-right" size="md" className={styles.optionArrow} />
        </a>
      </div>
    </AuthShell>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  options: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    marginTop: theme.spacing(1),
  }),
  option: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.lg,
    background: `color-mix(in srgb, ${theme.colors.background.primary} 82%, transparent)`,
    backdropFilter: 'blur(12px)',
    color: theme.colors.text.primary,
    textDecoration: 'none',
    transition: 'border-color .2s, background .2s, transform .2s',
    '&:hover': {
      borderColor: theme.colors.primary.border,
      background: `color-mix(in srgb, ${theme.colors.background.primary} 92%, transparent)`,
      transform: 'translateY(-1px)',
    },
    '&:hover svg:last-child': { transform: 'translateX(2px)' },
  }),
  optionIcon: css({
    display: 'grid',
    placeItems: 'center',
    width: 44,
    height: 44,
    flexShrink: 0,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.primary.subtleBackground,
    color: theme.colors.primary.text,
  }),
  optionBody: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    flex: 1,
    minWidth: 0,
  }),
  optionTitle: css({ fontSize: theme.typography.base.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  optionDetail: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
  }),
  optionArrow: css({ color: theme.colors.text.secondary, flexShrink: 0, transition: 'transform .2s' }),
});
