import { css, cx } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Icon, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';

export interface NextStepsProps {
  devices: number;
  online: number;
  alertRules: number;
  canAlerts: boolean;
  canEnrol?: boolean;
  canTelemetry?: boolean;
}

function enrolStep(devices: number): Step {
  return {
    id: 'enrol',
    icon: 'smartphone',
    title: 'Enrol your first phone',
    detail: 'Install the mini agent, start it from the notification, then approve the request from the inbox.',
    to: '/app/devices',
    done: devices > 0,
  };
}

function telemetryStep(online: number): Step {
  return {
    id: 'telemetry',
    icon: 'activity',
    title: 'Watch a device live',
    detail: 'CPU, memory, battery and thermal, a few seconds behind real time.',
    to: '/app/telemetry',
    done: online > 0,
  };
}

function alertStep(alertRules: number): Step {
  return {
    id: 'alert',
    icon: 'bell',
    title: 'Set up an alert rule',
    detail: 'Get told when a phone goes offline or runs hot, before it matters.',
    to: '/app/alerts',
    done: alertRules > 0,
  };
}

interface Step {
  id: string;
  icon: IconName;
  title: string;
  detail: string;
  to: string;
  done: boolean;
}

export function NextSteps({
  devices,
  online,
  alertRules,
  canAlerts,
  canEnrol = true,
  canTelemetry = true,
}: NextStepsProps) {
  const styles = useStyles2(getStyles);

  const steps: Step[] = [
    ...(canEnrol ? [enrolStep(devices)] : []),
    ...(canTelemetry ? [telemetryStep(online)] : []),
    ...(canAlerts ? [alertStep(alertRules)] : []),
  ];

  const doneCount = steps.filter((step) => step.done).length;

  return (
    <section className={styles.wrap} aria-label="Next steps">
      <header className={styles.head}>
        <h2 className={styles.heading}>Next steps</h2>
        <span className={styles.meta}>
          {doneCount} of {steps.length} done
        </span>
      </header>

      <div className={styles.grid}>
        {steps.map((step) => (
          <Link key={step.id} to={step.to as never} className={cx(styles.card, step.done && styles.done)}>
            <span className={styles.icon} aria-hidden>
              <Icon name={step.icon} size="md" />
            </span>
            <span className={styles.copy}>
              <span className={styles.titleRow}>
                <span className={styles.title}>{step.title}</span>
                {step.done ? (
                  <span className={styles.badge}>
                    <Icon name="check" size="xs" />
                    Done
                  </span>
                ) : null}
              </span>
              <span className={styles.detail}>{step.detail}</span>
            </span>
            <Icon name="chevron-right" size="sm" />
          </Link>
        ))}
      </div>
    </section>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  head: css({ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: theme.spacing(2) }),
  heading: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  meta: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    fontVariantNumeric: 'tabular-nums',
  }),
  grid: css({
    display: 'grid',
    gap: theme.spacing(1.5),
    gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))',
  }),
  card: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1.5),
    padding: theme.spacing(2),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: 'inherit',
    textDecoration: 'none',
    transition: theme.transitions.create(['border-color', 'background'], { duration: 120 }),
    '&:hover': { borderColor: theme.colors.border.strong, background: theme.colors.background.secondary },
    '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: 2 },
  }),
  done: css({
    background: theme.colors.background.secondary,
  }),
  icon: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 34,
    height: 34,
    flexShrink: 0,
    borderRadius: theme.shape.radius.md,
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
  }),
  copy: css({ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0, flexGrow: 1 }),
  titleRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  title: css({
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  badge: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 2,
    padding: `0 ${theme.spacing(0.75)}`,
    borderRadius: theme.shape.radius.pill,
    border: `1px solid ${theme.colors.success.border}`,
    color: theme.colors.success.text,
    fontSize: theme.typography.sm.fontSize,
  }),
  detail: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    lineHeight: 1.45,
  }),
});
