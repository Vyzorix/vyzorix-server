import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { AlertInstance } from '@/hooks/alerts';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { filterTableStyles } from '@/ui/components/shared/table';
import { AlertStateBadge } from './alert-state-badge';
import { formatAlertValue } from '../format';

export function AlertInstanceTable({ instances }: { instances: AlertInstance[] }) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);

  if (instances.length === 0) {
    return <span className={styles.muted}>No instances.</span>;
  }

  return (
    <div className={table.wrapper}>
      <table className={table.table}>
        <thead>
          <tr>
            <th className={table.headCell}>Labels</th>
            <th className={table.headCell}>State</th>
            <th className={table.headCell}>Value</th>
            <th className={table.headCell}>Since</th>
            <th className={table.headCell}>Evaluated</th>
          </tr>
        </thead>
        <tbody>
          {instances.map((instance, index) => (
            <tr key={`${instance.labels ? Object.values(instance.labels).join('|') : index}`}>
              <td className={table.cell}>
                {instance.labels && Object.keys(instance.labels).length > 0
                  ? Object.entries(instance.labels).map(([key, value]) => (
                      <span key={key} className={styles.label}>
                        {key}={value}
                      </span>
                    ))
                  : 'estate'}
              </td>
              <td className={table.cell}>
                <AlertStateBadge state={instance.state} />
              </td>
              <td className={table.cell}>{formatAlertValue(instance.value)}</td>
              <td className={table.cell}>{instance.since ? formatDateTime(instance.since) : '—'}</td>
              <td className={table.cell}>
                {instance.evaluated_at ? formatDateTime(instance.evaluated_at) : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  label: css({
    display: 'inline-block',
    marginRight: theme.spacing(0.5),
    padding: `1px ${theme.spacing(0.5)}`,
    borderRadius: 4,
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
});
