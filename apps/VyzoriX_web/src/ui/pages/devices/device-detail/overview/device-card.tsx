import type { ReactNode } from 'react';
import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface DeviceCardProps {
  title: string;
  children: ReactNode;
  actions?: ReactNode;
}

export function DeviceCard({ title, children, actions }: DeviceCardProps) {
  const styles = useStyles2(getStyles);
  return (
    <section className={styles.card}>
      <header className={styles.header}>
        <h2 className={styles.title}>{title}</h2>
        {actions ? <div className={styles.actions}>{actions}</div> : null}
      </header>
      <div className={styles.body}>{children}</div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  card: css({
    display: 'flex',
    flexDirection: 'column',
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    overflow: 'hidden',
  }),
  header: css({
    display: 'flex',
    justifyContent: 'space-between',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: `${theme.spacing(1.25)} ${theme.spacing(2)}`,
    background: theme.colors.primary.main,
    borderBottom: `1px solid ${theme.colors.primary.mainEmphasis}`,
    '& > *': { color: theme.colors.primary.contrastText },
  }),
  title: css({
    margin: 0,
    fontSize: theme.typography.h6.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.primary.contrastText,
  }),
  actions: css({ display: 'flex', gap: theme.spacing(0.5), flexWrap: 'wrap' }),
  body: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(2),
  }),
});
