import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface AlertSummary {
  firing: number;
  pending: number;
  noData: number;
  error: number;
  enabled: number;
  disabled: number;
}

export function AlertSummaryCards({ summary }: { summary: AlertSummary }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.grid}>
      <Stat label="Firing" value={summary.firing} tone="error" />
      <Stat label="Pending" value={summary.pending} tone="warning" />
      <Stat label="No data" value={summary.noData} tone="info" />
      <Stat label="Error" value={summary.error} tone="error" />
      <Stat label="Enabled rules" value={summary.enabled} />
      <Stat label="Disabled rules" value={summary.disabled} />
    </div>
  );
}

function Stat({ label, value, tone }: { label: string; value: number; tone?: 'error' | 'warning' | 'info' }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.stat}>
      <span className={styles.value} data-tone={tone ?? 'default'}>
        {value}
      </span>
      <span className={styles.label}>{label}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(120px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  value: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    '&[data-tone="error"]': { color: theme.colors.error.text },
    '&[data-tone="warning"]': { color: theme.colors.warning.text },
    '&[data-tone="info"]': { color: theme.colors.info.text },
  }),
  label: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
