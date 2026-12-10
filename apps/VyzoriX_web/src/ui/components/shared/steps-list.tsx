import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Icon, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';

export interface StepItem {
  title: string;
  detail: string;
  icon?: IconName;
  to?: string;
  search?: Record<string, string>;
}

export interface StepsListProps {
  steps: StepItem[];
  label: string;
}

export function StepsList({ steps, label }: StepsListProps) {
  const styles = useStyles2(getStyles);

  return (
    <ol className={styles.steps} aria-label={label}>
      {steps.map((step, index) => {
        const body = (
          <>
            <span className={styles.index} aria-hidden>
              {index + 1}
            </span>
            {step.icon ? (
              <span className={styles.icon} aria-hidden>
                <Icon name={step.icon} size="sm" />
              </span>
            ) : null}
            <span className={styles.copy}>
              <span className={styles.title}>{step.title}</span>
              <span className={styles.detail}>{step.detail}</span>
            </span>
            {step.to ? <Icon name="chevron-right" size="sm" /> : null}
          </>
        );

        return (
          <li key={step.title}>
            {step.to ? (
              <Link to={step.to as never} search={step.search as never} className={styles.step}>
                {body}
              </Link>
            ) : (
              <div className={styles.step}>{body}</div>
            )}
          </li>
        );
      })}
    </ol>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  steps: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    display: 'grid',
    gap: theme.spacing(1),
    maxWidth: 720,
    width: '100%',
    alignSelf: 'center',
  }),
  step: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: 'inherit',
    textDecoration: 'none',
    '&[href]:hover': { borderColor: theme.colors.border.strong, background: theme.colors.background.secondary },
    '&[href]:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: 2 },
  }),
  index: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 24,
    height: 24,
    flexShrink: 0,
    borderRadius: '50%',
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  icon: css({ display: 'inline-flex', color: theme.colors.text.secondary, flexShrink: 0 }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flexGrow: 1 }),
  title: css({
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  detail: css({
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.5,
    color: theme.colors.text.secondary,
  }),
});
