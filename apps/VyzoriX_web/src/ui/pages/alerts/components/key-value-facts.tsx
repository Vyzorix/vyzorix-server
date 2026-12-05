import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export function KeyValueFacts({
  values,
  empty = '—',
}: {
  values?: Record<string, string>;
  empty?: string;
}) {
  const styles = useStyles2(getStyles);
  const entries = Object.entries(values ?? {});
  if (entries.length === 0) return <span className={styles.empty}>{empty}</span>;
  return (
    <span className={styles.list}>
      {entries.map(([key, value]) => (
        <span key={key} className={styles.chip}>
          {key}={value}
        </span>
      ))}
    </span>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  list: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5) }),
  chip: css({
    display: 'inline-block',
    padding: `1px ${theme.spacing(0.5)}`,
    borderRadius: 4,
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    overflowWrap: 'anywhere',
  }),
  empty: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
