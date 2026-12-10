import { css } from '@emotion/css';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { ReactNode } from 'react';
import { pickDocHint, useDocHintAudience } from '@/hooks/use-doc-hints';

export interface DocHintProps {

  children?: ReactNode;

  href: string;

  label: string;

  action?: ReactNode;

  newUser?: ReactNode;

  returning?: ReactNode | ReactNode[];

  familiar?: ReactNode | ReactNode[];
}

export function DocHint({
  children,
  href,
  label,
  action,
  newUser,
  returning,
  familiar,
}: DocHintProps) {
  const styles = useStyles2(getStyles);
  const { stage } = useDocHintAudience();

  const stageCopy =
    stage === 'new'
      ? newUser
      : stage === 'familiar'
        ? (pickDocHint(familiar) ?? pickDocHint(returning))
        : pickDocHint(returning);
  const copy = stageCopy ?? children;

  return (
    <div className={styles.hint} role="note" data-doc-hint-stage={stage}>
      <Icon name="info" size="sm" className={styles.icon} />
      <span className={styles.text}>
        {copy}{' '}
        <a className={styles.link} href={href} target="_blank" rel="noreferrer">
          {label}
          <Icon name="external-link" size="xs" className={styles.linkIcon} />
        </a>
        {action ? <span className={styles.action}>{action}</span> : null}
      </span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  hint: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1),
    padding: `${theme.spacing(1)} ${theme.spacing(1.5)}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.info.subtleBackground,
    border: `1px solid ${theme.colors.info.subtleBorder}`,
    color: theme.colors.info.text,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
  }),
  icon: css({ flex: '0 0 auto', marginTop: 2 }),
  text: css({ minWidth: 0 }),
  link: css({
    color: theme.colors.info.text,
    fontWeight: theme.typography.fontWeightMedium,
    textDecoration: 'underline',
    textUnderlineOffset: 2,
    whiteSpace: 'nowrap',
  }),
  linkIcon: css({ marginLeft: 3, verticalAlign: 'text-top' }),
  action: css({ display: 'inline-flex', marginLeft: theme.spacing(1), verticalAlign: 'middle' }),
});
