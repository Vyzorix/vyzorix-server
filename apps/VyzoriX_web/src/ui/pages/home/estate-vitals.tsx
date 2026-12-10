import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { AlertSummaryResult } from '@/hooks/alerts';
import type { DashboardStats } from '@/hooks/device';

export interface EstateVitalsProps {
  stats?: DashboardStats;
  alerts?: AlertSummaryResult;
  pendingRequests: number;
  canInbox?: boolean;
  canAlerts: boolean;
  onOpenInbox: () => void;
}

type Tone = 'default' | 'success' | 'warning' | 'error';

export function EstateVitals({
  stats,
  alerts,
  pendingRequests,
  canInbox = true,
  canAlerts,
  onOpenInbox,
}: EstateVitalsProps) {
  const styles = useStyles2(getStyles);

  const total = stats?.total_devices ?? 0;
  const online = stats?.online_devices ?? 0;
  const offline = stats?.offline_devices ?? 0;
  const firing = alerts?.firing ?? 0;

  return (
    <section className={styles.strip} aria-label="Estate at a glance">
      <Figure
        to="/app/devices"
        value={total === 0 ? '—' : `${online}/${total}`}
        label="Devices online"
        hint={total === 0 ? 'No phones enrolled yet' : offline > 0 ? `${offline} offline` : 'All reachable'}
        tone={total === 0 ? 'warning' : offline > 0 ? 'warning' : 'success'}
      />
      {canAlerts ? (
        <Figure
          to="/app/alerts"
          value={firing}
          label="Firing alerts"
          hint={firing > 0 ? 'Needs a look' : 'All clear'}
          tone={firing > 0 ? 'error' : 'success'}
        />
      ) : null}
      {canInbox ? (
        <Figure
          onClick={onOpenInbox}
          value={pendingRequests}
          label="Awaiting approval"
          hint={pendingRequests > 0 ? 'Phones want to join' : 'Nothing waiting'}
          tone={pendingRequests > 0 ? 'warning' : 'default'}
        />
      ) : null}

    </section>
  );
}

function Figure({
  to,
  onClick,
  value,
  label,
  hint,
  tone,
}: {
  to?: string;
  onClick?: () => void;
  value: string | number;
  label: string;
  hint: string;
  tone: Tone;
}) {
  const styles = useStyles2(getStyles);

  const body = (
    <>
      <span className={styles.value} data-tone={tone}>
        {value}
      </span>
      <span className={styles.label}>{label}</span>
      <span className={styles.hint} data-tone={tone}>
        {hint}
      </span>
    </>
  );

  if (onClick) {
    return (
      <button type="button" onClick={onClick} className={styles.figure}>
        {body}
      </button>
    );
  }

  return (
    <Link to={(to ?? '/app') as never} className={styles.figure}>
      {body}
    </Link>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  strip: css({
    display: 'grid',
    gap: theme.spacing(1.5),
    gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))',
  }),
  figure: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: 2,
    font: 'inherit',
    textAlign: 'left',
    cursor: 'pointer',
    padding: theme.spacing(1.75),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: 'inherit',
    textDecoration: 'none',
    transition: theme.transitions.create(['border-color', 'background'], { duration: 120 }),
    '&:hover': {
      borderColor: theme.colors.border.strong,
      background: theme.colors.background.secondary,
    },
    '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: 2 },
  }),
  value: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    fontVariantNumeric: 'tabular-nums',
    '&[data-tone="success"]': { color: theme.colors.success.text },
    '&[data-tone="warning"]': { color: theme.colors.warning.text },
    '&[data-tone="error"]': { color: theme.colors.error.text },
  }),
  label: css({
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  hint: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '&[data-tone="warning"]': { color: theme.colors.warning.text },
    '&[data-tone="error"]': { color: theme.colors.error.text },
    '&[data-tone="success"]': { color: theme.colors.success.text },
  }),
});
