import { type ReactNode } from 'react';
import { css, cx } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export type HomeRowTone = 'online' | 'offline' | 'warning' | 'error' | 'muted';

export interface HomeRowProps {
  to?: string;
  params?: Record<string, string>;
  search?: Record<string, string | undefined>;
  leading?: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  trailing?: ReactNode;
  tone?: HomeRowTone;
}

export function HomeRow({ to, params, search, leading, title, subtitle, trailing, tone }: HomeRowProps) {
  const styles = useStyles2(getStyles);

  const body = (
    <>
      {leading ? <span className={styles.leading}>{leading}</span> : <span className={cx(styles.dot, styles[tone ?? 'muted'])} aria-hidden />}
      <span className={styles.copy}>
        <span className={styles.title}>{title}</span>
        {subtitle ? <span className={styles.subtitle}>{subtitle}</span> : null}
      </span>
      {trailing ? <span className={styles.trailing}>{trailing}</span> : null}
    </>
  );

  if (!to) return <div className={styles.row}>{body}</div>;

  return (
    <Link
      to={to as never}
      params={params as never}
      search={search as never}
      className={cx(styles.row, styles.interactive)}
    >
      {body}
    </Link>
  );
}

export function HomeRowList({ children, label }: { children: ReactNode; label?: string }) {
  const styles = useStyles2(getStyles);

  return (
    <ul className={styles.list} aria-label={label}>
      {children}
    </ul>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({
    display: 'flex',
    flexDirection: 'column',
    margin: 0,
    padding: 0,
    listStyle: 'none',
  }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    minHeight: 44,
    padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
    margin: `0 -${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.sm,
    color: 'inherit',
    textDecoration: 'none',
    '& + &': { borderTop: `1px solid ${theme.colors.border.weak}`, borderRadius: 0 },
  }),
  interactive: css({
    cursor: 'pointer',
    '&:hover': { background: theme.colors.action.hover },
    '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: -2 },
  }),
  leading: css({ display: 'inline-flex', flexShrink: 0 }),
  dot: css({
    width: 8,
    height: 8,
    flexShrink: 0,
    borderRadius: '50%',
    background: theme.colors.text.disabled,
  }),
  online: css({ background: theme.colors.success.text }),
  offline: css({ background: theme.colors.text.disabled }),
  warning: css({ background: theme.colors.warning.text }),
  error: css({ background: theme.colors.error.text }),
  muted: css({ background: theme.colors.text.disabled }),
  copy: css({ display: 'flex', flexDirection: 'column', minWidth: 0, flexGrow: 1 }),
  title: css({
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    fontSize: theme.typography.base.fontSize,
    color: theme.colors.text.primary,
  }),
  subtitle: css({
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  trailing: css({
    display: 'inline-flex',
    alignItems: 'center',
    flexShrink: 0,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    fontVariantNumeric: 'tabular-nums',
  }),
});
