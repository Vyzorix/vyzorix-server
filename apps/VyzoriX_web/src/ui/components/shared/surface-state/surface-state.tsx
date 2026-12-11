import type { ReactNode } from 'react';
import { css, cx } from '@emotion/css';
import { Blankslate, Icon, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';
import { TopicArt, type ArtTopic } from '@/lib/art';
import { emptyStateAvatar, type EmptyIllustration } from '@/lib/avatar';

export interface SurfaceStateProps {
  title: string;
  detail?: ReactNode;
  actions?: ReactNode;
  className?: string;
}

interface IllustrationProps extends SurfaceStateProps {
  illustration: EmptyIllustration;
  children?: ReactNode;
}

export interface ArtSurfaceProps extends SurfaceStateProps {
  topic: ArtTopic;
  size?: number;

  animate?: boolean;
  children?: ReactNode;
}

interface StatusProps extends SurfaceStateProps {
  icon?: IconName;
  illustration?: EmptyIllustration;
  tone: 'error' | 'warning' | 'success' | 'progress';
  children?: ReactNode;
}

export function EmptySurface({ illustration, title, detail, actions, children, className }: IllustrationProps) {
  const styles = useStyles2(getStyles);

  return (
    <div className={cx(styles.empty, className)} role="status">
      <img
        src={emptyStateAvatar(illustration)}
        alt=""
        aria-hidden="true"
        className={styles.illustration}
        width={260}
        height={260}
        draggable={false}
      />
      <p className={styles.emptyTitle}>{title}</p>
      {detail ? <div className={styles.emptyDetail}>{detail}</div> : null}
      {children}
      {actions ? <div className={styles.actions}>{actions}</div> : null}
    </div>
  );
}

export function ArtSurface({
  topic,
  title,
  detail,
  actions,
  children,
  size = 200,
  animate = true,
  className,
}: ArtSurfaceProps) {
  return (
    <Blankslate className={className} role="status">
      <Blankslate.Visual>
        <TopicArt topic={topic} size={size} animate={animate} />
      </Blankslate.Visual>
      <Blankslate.Heading>{title}</Blankslate.Heading>
      {detail ? <Blankslate.Description>{detail}</Blankslate.Description> : null}
      {children}
      {actions ? <Blankslate.Actions>{actions}</Blankslate.Actions> : null}
    </Blankslate>
  );
}

export function StatusSurface({
  icon,
  illustration,
  tone,
  title,
  detail,
  actions,
  children,
  className,
}: StatusProps) {
  const styles = useStyles2(getStyles, tone);

  if (illustration) {
    return (
      <div className={cx(styles.illustratedStatus, className)} role="status" data-tone={tone}>
        <img
          src={emptyStateAvatar(illustration)}
          alt=""
          aria-hidden="true"
          className={styles.statusIllustration}
          width={220}
          height={220}
          draggable={false}
        />
        <div className={styles.illustratedBody}>
          <p className={styles.statusTitle}>{title}</p>
          {detail ? <div className={styles.statusDetail}>{detail}</div> : null}
          {children}
          {actions ? <div className={styles.illustratedActions}>{actions}</div> : null}
        </div>
      </div>
    );
  }

  return (
    <div className={cx(styles.status, className)} role="status" data-tone={tone}>
      {icon ? (
        <span className={styles.statusIcon} aria-hidden="true">
          <Icon name={icon} size="xl" />
        </span>
      ) : null}
      <div className={styles.statusBody}>
        <p className={styles.statusTitle}>{title}</p>
        {detail ? <div className={styles.statusDetail}>{detail}</div> : null}
        {children}
        {actions ? <div className={styles.actions}>{actions}</div> : null}
      </div>
    </div>
  );
}

function toneColor(theme: VyzorixTheme, tone: StatusProps['tone']): string {
  switch (tone) {
    case 'error':
      return theme.colors.error.text;
    case 'warning':
      return theme.colors.warning.text;
    case 'success':
      return theme.colors.success.text;
    default:
      return theme.colors.primary.text;
  }
}

const getStyles = (theme: VyzorixTheme, tone?: StatusProps['tone']) => ({
  empty: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(6)} ${theme.spacing(3)}`,
    textAlign: 'center',
  }),
  illustration: css({
    width: 260,
    height: 260,

    marginBottom: theme.spacing(1),
    userSelect: 'none',
    [theme.breakpoints.down('md')]: { width: 200, height: 200 },
  }),
  art: css({
    width: 200,
    height: 200,
    marginBottom: theme.spacing(1),
    borderRadius: theme.shape.radius.lg,
    userSelect: 'none',
    [theme.breakpoints.down('md')]: { width: 160, height: 160 },
  }),
  emptyTitle: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    letterSpacing: '-0.01em',
  }),
  emptyDetail: css({
    margin: 0,
    maxWidth: 460,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.65,
    color: theme.colors.text.secondary,
  }),
  status: css({
    display: 'flex',
    gap: theme.spacing(1.5),
    alignItems: 'flex-start',
    padding: theme.spacing(2),
    border: `1px dashed ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    color: theme.colors.text.secondary,
  }),
  statusIcon: css({ display: 'flex', flexShrink: 0, paddingTop: 2, color: tone ? toneColor(theme, tone) : undefined }),
  illustratedStatus: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    textAlign: 'center',
    gap: theme.spacing(2),
    padding: `${theme.spacing(5)} ${theme.spacing(3)}`,
    border: `1px dashed ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  statusIllustration: css({
    width: 220,
    height: 220,
    userSelect: 'none',
    [theme.breakpoints.down('md')]: { width: 170, height: 170 },
  }),
  illustratedBody: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    maxWidth: 520,
  }),
  illustratedActions: css({
    display: 'flex',
    flexWrap: 'wrap',
    justifyContent: 'center',
    gap: theme.spacing(1),
    marginTop: theme.spacing(1),
  }),
  statusBody: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.75), minWidth: 0 }),
  statusTitle: css({
    margin: 0,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  statusDetail: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  actions: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
});
