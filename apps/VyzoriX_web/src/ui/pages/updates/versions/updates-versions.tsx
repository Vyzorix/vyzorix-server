import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useState } from 'react';
import { useVersions } from '@/hooks/updates';
import { PermissionAction } from '@/ui/components/shared/permission-action';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { formatBytes, releaseTypeLabel, VERSION_STATUS_OPTIONS } from '../format';
import { UpdatesPagination } from '../components/updates-pagination';
import { VersionStatusBadge } from '../components/push-status-badge';

const PAGE_SIZE = 20;

export function UpdatesVersions({ onPush }: { onPush: (version: string) => void }) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(1);
  const query = useVersions({
    status: status === 'all' ? undefined : status,
    page,
    limit: PAGE_SIZE,
  });

  if (query.isLoading) return <LoadingPlaceholder text="Loading versions…" />;

  if (query.isError) {
    return (
      <ApiErrorSurface
        title="Could not load versions"
        error={query.error}
        onRetry={() => void query.refetch()}
      />
    );
  }

  const versions = query.data?.versions ?? [];
  const pagination = query.data?.pagination;

  return (
    <div className={styles.stack}>
      <div className={styles.toolbar}>
        <Combobox
          options={VERSION_STATUS_OPTIONS}
          value={status}
          onChange={(next) => {
            setStatus(next ?? 'all');
            setPage(1);
          }}
          aria-label="Version status"
        />
        <span className={styles.count}>{pagination?.total ?? versions.length} versions</span>
      </div>

      {versions.length === 0 ? (
        <EmptySurface
          illustration="scheduler"
          title="No versions have been synced yet."
          detail="Sync from GitHub or let the release webhook publish a version."
        />
      ) : (
        <>
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Version</th>
                  <th className={table.headCell}>Release</th>
                  <th className={table.headCell}>Status</th>
                  <th className={table.headCell}>APK</th>
                  <th className={table.headCell}>Size</th>
                  <th className={table.headCell}>Released</th>
                  <th className={table.headCell} />
                </tr>
              </thead>
              <tbody>
                {versions.map((version) => (
                  <tr key={version.id || version.version}>
                    <td className={table.cell}>{version.version}</td>
                    <td className={table.cell}>{releaseTypeLabel(version.releaseType)}</td>
                    <td className={table.cell}>
                      <VersionStatusBadge status={version.isLatest ? 'latest' : 'previous'} />
                    </td>
                    <td className={table.cell}>{version.apkFilename || '—'}</td>
                    <td className={table.cell}>{formatBytes(version.apkSize)}</td>
                    <td className={table.cell}>{formatDateTime(version.releaseDate.getTime())}</td>
                    <td className={table.cell}>
                      <PermissionAction action="updates.write" scope="updates:*">
                        <Button variant="secondary" size="sm" onClick={() => onPush(version.version)}>
                          Push
                        </Button>
                      </PermissionAction>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <UpdatesPagination
            page={pagination?.page ?? page}
            totalPages={pagination?.totalPages ?? 1}
            total={pagination?.total}
            onChange={setPage}
          />
        </>
      )}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  count: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
