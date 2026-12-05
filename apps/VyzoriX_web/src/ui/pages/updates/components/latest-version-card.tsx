import { css } from '@emotion/css';
import { Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import type { UpdateVersion } from '@/hooks/updates';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { formatBytes, releaseTypeLabel } from '../format';

export function LatestVersionCard({ latest }: { latest?: UpdateVersion }) {
  const styles = useStyles2(getStyles);

  return (
    <Card heading="Latest version">
      {latest ? (
        <div className={styles.stack}>
          <div className={styles.headline}>
            <span className={styles.version}>{latest.version}</span>
            <span className={styles.pill}>{releaseTypeLabel(latest.releaseType)}</span>
          </div>
          <dl className={styles.meta}>
            <div className={styles.metaRow}>
              <dt className={styles.metaLabel}>APK</dt>
              <dd className={styles.metaValue}>{latest.apkFilename || '—'}</dd>
            </div>
            <div className={styles.metaRow}>
              <dt className={styles.metaLabel}>Size</dt>
              <dd className={styles.metaValue}>{formatBytes(latest.apkSize)}</dd>
            </div>
            <div className={styles.metaRow}>
              <dt className={styles.metaLabel}>Released</dt>
              <dd className={styles.metaValue}>{formatDateTime(latest.releaseDate.getTime())}</dd>
            </div>
            <div className={styles.metaRow}>
              <dt className={styles.metaLabel}>SHA-256</dt>
              <dd className={`${styles.metaValue} ${styles.sha}`}>{latest.sha256 || '—'}</dd>
            </div>
          </dl>
        </div>
      ) : (
        <span className={styles.muted}>No version has been synced yet.</span>
      )}
    </Card>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  headline: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  version: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  pill: css({
    padding: `2px ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  meta: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1),
    margin: 0,
  }),
  metaRow: css({ display: 'flex', flexDirection: 'column', gap: 2 }),
  metaLabel: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  metaValue: css({ margin: 0, color: theme.colors.text.primary, fontSize: theme.typography.sm.fontSize }),
  sha: css({ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', overflowWrap: 'anywhere' }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
