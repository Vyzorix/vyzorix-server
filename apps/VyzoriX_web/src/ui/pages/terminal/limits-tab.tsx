import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

const LIMITS = [
  { label: 'Closes after', value: '15m', note: 'no activity' },
  { label: 'Session lifetime', value: '2h', note: 'maximum time open' },
  { label: 'Sessions at once', value: '4', note: 'on one device' },
  { label: 'Output buffer', value: '64', note: 'chunks waiting to display' },
  { label: 'Queued output', value: '256', note: 'chunks held on a slow link' },
  { label: 'Largest update', value: '64 KiB', note: 'data per update' },
];

const NOTES = [
  'Your role decides what you can do here. Some members can open a shell; others can only view recordings.',
  'A session keeps running when you close the tab. Reopen it from Sessions until it expires.',
  'Sessions survive brief connection drops, so you can pick up where you left off.',
  'The terminal and the Files tab show the same files on the device.',
];

export function LimitsTab() {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.wrap}>
      <div className={styles.grid}>
        {LIMITS.map((limit) => (
          <div key={limit.label} className={styles.panel}>
            <span className={styles.label}>{limit.label}</span>
            <span className={styles.value}>{limit.value}</span>
            <span className={styles.note}>{limit.note}</span>
          </div>
        ))}
      </div>
      <ul className={styles.notes}>
        {NOTES.map((note) => (
          <li key={note}>{note}</li>
        ))}
      </ul>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  notes: css({
    margin: 0,
    paddingLeft: theme.spacing(2.5),
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(200px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  panel: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  label: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  value: css({
    fontSize: theme.typography.xxl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  note: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
  }),
});
