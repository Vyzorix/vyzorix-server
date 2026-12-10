import { css } from '@emotion/css';
import type { ReactNode } from 'react';
import {
  ThemeContext,
  getThemeById,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { authHero } from '@/lib/auth-image';
import { AppVersion } from '@/ui/components/shared/app-version';

const AUTH_THEME = getThemeById('dark');

export function AuthShell({
  title,
  subtitle,
  children,
  footer,
  width = 440,
}: {
  title: string;
  subtitle?: string;
  children: ReactNode;
  footer?: ReactNode;
  width?: number;
}) {
  return (
    <ThemeContext.Provider value={AUTH_THEME}>
      <AuthShellContent title={title} subtitle={subtitle} footer={footer} width={width}>
        {children}
      </AuthShellContent>
    </ThemeContext.Provider>
  );
}

function AuthShellContent({
  title,
  subtitle,
  children,
  footer,
  width,
}: {
  title: string;
  subtitle?: string;
  children: ReactNode;
  footer?: ReactNode;
  width: number;
}) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.page}>
      <div
        className={styles.background}
        style={{ backgroundImage: `url(${authHero})` }}
        aria-hidden="true"
      />
      <div className={styles.overlay} aria-hidden="true" />

      <div className={styles.content} style={{ maxWidth: width }}>
        <a href="/" className={styles.brand} aria-label="Vyzorix home">
          <img src="/brand/vyzorix_wordmark_dark.svg" alt="Vyzorix" height={24} />
        </a>

        <div className={styles.panel}>
          <header className={styles.header}>
            <h1 className={styles.title}>{title}</h1>
            {subtitle ? <p className={styles.subtitle}>{subtitle}</p> : null}
          </header>
          {children}
          {footer ? <div className={styles.footer}>{footer}</div> : null}
        </div>

        <div className={styles.legal}>
          <a href="/">Home</a>
          <span aria-hidden="true">·</span>
          <a href="/legal/terms">Terms</a>
          <span aria-hidden="true">·</span>
          <a href="/legal/privacy">Privacy</a>
          <span aria-hidden="true">·</span>
          <AppVersion />
        </div>
      </div>
    </div>
  );
}

export function AuthSwitch({ prompt, href, label }: { prompt: string; href: string; label: string }) {
  const styles = useStyles2(getStyles);

  return (
    <p className={styles.switchLine}>
      {prompt} <a href={href}>{label}</a>
    </p>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  page: css({
    position: 'relative',
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    minHeight: '100vh',
    width: '100%',
    overflow: 'hidden',
    padding: `${theme.spacing(4)} ${theme.spacing(2)}`,
    background: theme.colors.background.canvas,
    color: theme.colors.text.primary,
  }),
  background: css({
    position: 'fixed',
    inset: 0,
    zIndex: 0,
    backgroundSize: 'cover',
    backgroundPosition: 'center',
    backgroundRepeat: 'no-repeat',
  }),
  overlay: css({
    position: 'fixed',
    inset: 0,
    zIndex: 1,
    background:
      'linear-gradient(135deg, rgba(9, 9, 11, 0.86) 0%, rgba(9, 9, 11, 0.68) 48%, rgba(9, 9, 11, 0.90) 100%)',
  }),
  content: css({
    position: 'relative',
    zIndex: 2,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    width: '100%',
  }),
  brand: css({
    display: 'inline-flex',
    alignSelf: 'center',
    textDecoration: 'none',
    filter: 'drop-shadow(0 1px 6px rgba(0,0,0,.6))',
  }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    width: '100%',
    textShadow: '0 1px 4px rgba(0,0,0,.55)',
  }),
  header: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  title: css({
    margin: 0,
    color: 'rgba(255,255,255,.96)',
    fontSize: theme.typography.h2.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    letterSpacing: '-0.02em',
  }),
  subtitle: css({
    margin: 0,
    color: 'rgba(255,255,255,.66)',
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
  }),
  footer: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    paddingTop: theme.spacing(2),
    borderTop: '1px solid rgba(255,255,255,.16)',
  }),
  legal: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1),
    color: 'rgba(255,255,255,.60)',
    fontSize: theme.typography.size.xs,
    textShadow: '0 1px 3px rgba(0,0,0,.6)',
    '& a': {
      color: 'inherit',
      textDecoration: 'none',
      '&:hover': { color: 'rgba(255,255,255,.92)', textDecoration: 'underline' },
    },
  }),
  switchLine: css({
    margin: 0,
    textAlign: 'center',
    color: 'rgba(255,255,255,.66)',
    fontSize: theme.typography.sm.fontSize,
    '& a': {
      color: theme.colors.primary.text,
      fontWeight: theme.typography.fontWeightMedium,
      textDecoration: 'none',
    },
    '& a:hover': { textDecoration: 'underline' },
  }),
});
