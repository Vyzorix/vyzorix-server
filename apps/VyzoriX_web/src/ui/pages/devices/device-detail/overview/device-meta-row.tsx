import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface DeviceMetaRowProps {
  label: string;
  value: React.ReactNode;
}

export function DeviceMetaRow({ label, value }: DeviceMetaRowProps) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.row}>
      <span className={styles.label}>{label}</span>
      <span className={styles.value}>{value}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  row: css({
    display: 'flex',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    fontSize: theme.typography.sm.fontSize,
  }),
  label: css({ color: theme.colors.text.secondary }),
  value: css({ color: theme.colors.text.primary, textAlign: 'right', wordBreak: 'break-word' }),
});
