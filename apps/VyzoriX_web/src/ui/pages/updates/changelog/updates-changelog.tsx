import { css } from '@emotion/css';
import {
  Combobox,
  LoadingPlaceholder,
  Tag,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo, useState } from 'react';
import { useChangelog, useVersions } from '@/hooks/updates';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { releaseTypeLabel } from '../format';

export function UpdatesChangelog() {
  const styles = useStyles2(getStyles);
  const [version, setVersion] = useState('all');
  const versions = useVersions({ limit: 50 });
  const changelog = useChangelog(version === 'all' ? undefined : version);

  const options = useMemo(
    () => [
      { value: 'all', label: 'All versions' },
      ...(versions.data?.versions ?? []).map((item) => ({
        value: item.version,
        label: item.version,
      })),
    ],
    [versions.data?.versions],
  );

  const grouped = useMemo(() => {
    const groups = new Map<string, { date: Date; type: string; notes: string }[]>();
    for (const entry of changelog.data ?? []) {
      const key = entry.version || 'Unknown version';
      const list = groups.get(key) ?? [];
      list.push({ date: entry.date, type: entry.type, notes: entry.notes });
      groups.set(key, list);
    }
    return [...groups.entries()];
  }, [changelog.data]);

  if (changelog.isLoading) return <LoadingPlaceholder text="Loading changelog…" />;

  if (changelog.isError) {
    return (
      <ApiErrorSurface
        title="Could not load the changelog"
        error={changelog.error}
        onRetry={() => void changelog.refetch()}
      />
    );
  }

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Combobox
          options={options}
          value={version}
          onChange={(next) => setVersion(next ?? 'all')}
          aria-label="Version"
        />
      </div>

      {grouped.length === 0 ? (
        <EmptySurface
          illustration="browse"
          title="No changelog entries yet."
          detail="Entries appear after a release is synced."
        />
      ) : (
        <div className={styles.groups}>
          {grouped.map(([versionKey, entries]) => (
            <section key={versionKey} className={styles.group}>
              <header className={styles.groupHeader}>
                <h2 className={styles.version}>{versionKey}</h2>
                <span className={styles.date}>
                  {entries[0]?.date ? formatDateTime(entries[0].date.getTime()) : ''}
                </span>
              </header>
              <ul className={styles.entries}>
                {entries.map((entry, index) => (
                  <li key={`${versionKey}-${index}`} className={styles.entry}>
                    <Tag name={releaseTypeLabel(entry.type)} />
                    <p className={styles.notes}>{entry.notes || '—'}</p>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  groups: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  group: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    padding: theme.spacing(2),
  }),
  groupHeader: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    marginBottom: theme.spacing(1),
  }),
  version: css({
    margin: 0,
    fontSize: theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  date: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  entries: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  entry: css({ display: 'flex', alignItems: 'flex-start', gap: theme.spacing(1) }),
  notes: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'pre-wrap',
  }),
});
