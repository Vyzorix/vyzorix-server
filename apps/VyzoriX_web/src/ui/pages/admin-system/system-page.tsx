import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Badge, Button, Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { AppVersion } from '@/ui/components/shared/app-version';
import { useCapabilities } from '@/hooks/_shared';
import { useCheckConnectivity, useConnectivity } from '@/hooks/connectivity';
import { useInstanceAdmins, useInstanceMetrics, useInstanceSystem } from '@/hooks/instance';
import { useVyzorTranslation } from '@/hooks/i18n';
import { useUpdateStatus } from '@/hooks/updates';

import { APP_VERSION } from '@/lib/app-version';
import { formatTimestamp } from '@/lib/preferences/format';

const RELEASES_URL = 'https://github.com/Vyzorix/vyzorix-server/releases';
const DOCS_URL = 'https://vyzorix.github.io/documentation/';
const SUPPORT_BUNDLE_URL = '/v1/instance/support-bundle';

function formatUptime(
  seconds: number | undefined,
  t: (key: string, options?: { defaultValue?: string; [key: string]: unknown }) => string,
): string {
  if (seconds === undefined) return '—';
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return t('system.uptimeDays', { days, hours, defaultValue: '{{days}}d {{hours}}h' });
  if (hours > 0) return t('system.uptimeHours', { hours, minutes, defaultValue: '{{hours}}h {{minutes}}m' });
  return t('system.uptimeMinutes', { minutes, defaultValue: '{{minutes}}m' });
}

function formatNumber(value: number | undefined): string {
  return value === undefined ? '—' : value.toLocaleString();
}

function formatBytes(value: number | undefined): string {
  if (value === undefined) return '—';
  return `${(value / 1024 ** 3).toFixed(1)} GB`;
}

function formatSeconds(value: number | undefined): string {
  return value === undefined ? '—' : `${(value * 1000).toFixed(1)} ms`;
}

export function SystemPage() {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const connectivity = useConnectivity();
  const { check, checking } = useCheckConnectivity();
  const admins = useInstanceAdmins(capabilities.hasInstanceAccess);
  const updates = useUpdateStatus({ enabled: capabilities.hasInstanceAccess });
  const system = useInstanceSystem(capabilities.hasInstanceAccess);
  const metrics = useInstanceMetrics(capabilities.hasInstanceAccess);
  const { t } = useVyzorTranslation();

  if (!capabilities.hasInstanceAccess) {
    return (
      <Page
        title={t('system.title', { defaultValue: 'System' })}
        subTitle={t('system.subtitleShort', { defaultValue: 'What this deployment is running' })}
      >
        <EmptySurface
          illustration="activity"
          title={t('system.gate.title', { defaultValue: 'Instance authority required' })}
          detail={t('system.gate.detail', {
            defaultValue:
              'This page reports deployment-wide build and runtime details. Your account does not hold instance authority, so it is not available.',
          })}
        />
      </Page>
    );
  }

  const activeAdmins = admins.users.filter((user) => !user.disabled).length;
  const latest = updates.data?.latest;
  const sync = updates.data?.sync;

  return (
    <Page
      title={t('system.title', { defaultValue: 'System' })}
      subTitle={t('system.subtitle', {
        defaultValue:
          'What this deployment is running, what it can reach, and which agent release it ships.',
      })}
    >
      <div className={styles.grid}>
        <Card heading={t('system.card.console', { defaultValue: 'Console' })}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.version', { defaultValue: 'Version' })}</dt>
              <dd>
                <AppVersion />
              </dd>
            </div>
            <div>
              <dt>{t('system.channel', { defaultValue: 'Channel' })}</dt>
              <dd>
                <Badge
                  text={
                    APP_VERSION === 'dev'
                      ? t('system.channel.dev', { defaultValue: 'Development build' })
                      : t('system.channel.release', { defaultValue: 'Release' })
                  }
                  color={APP_VERSION === 'dev' ? 'warning' : 'success'}
                />
              </dd>
            </div>
            <div>
              <dt>{t('system.releaseNotes', { defaultValue: 'Release notes' })}</dt>
              <dd>
                <a href={RELEASES_URL} rel="noreferrer">
                  {t('system.taggedReleases', { defaultValue: 'Tagged releases' })}
                </a>
              </dd>
            </div>
            <div>
              <dt>{t('system.documentation', { defaultValue: 'Documentation' })}</dt>
              <dd>
                <a href={DOCS_URL} rel="noreferrer">
                  vyzorix.github.io/documentation
                </a>
              </dd>
            </div>
          </dl>
          <p className={styles.note}>
            {t('system.consoleNote', {
              defaultValue:
                'The version is baked in at build time from the git tag, so a bug report can name the exact release.',
            })}
          </p>
        </Card>

        <Card heading={t('system.card.server', { defaultValue: 'Server' })}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.apiVersion', { defaultValue: 'API version' })}</dt>
              <dd>{system.data?.version ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.uptime', { defaultValue: 'Uptime' })}</dt>
              <dd>{formatUptime(system.data?.uptime_seconds, t)}</dd>
            </div>
            <div>
              <dt>{t('system.goRuntime', { defaultValue: 'Go runtime' })}</dt>
              <dd>{system.data?.go_version ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.database', { defaultValue: 'Database' })}</dt>
              <dd>{system.data?.database ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.schema', { defaultValue: 'Schema' })}</dt>
              <dd>{system.data?.schema_version ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.devices', { defaultValue: 'Devices' })}</dt>
              <dd>{system.data?.device_count ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.organisations', { defaultValue: 'Organisations' })}</dt>
              <dd>{system.data?.org_count ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.users', { defaultValue: 'Users' })}</dt>
              <dd>{system.data?.user_count ?? '—'}</dd>
            </div>
          </dl>
          <p className={styles.note}>
            {t('system.serverNote', {
              defaultValue:
                'Reported by the API for this deployment. Counts include only active organisations.',
            })}
          </p>
        </Card>

        <Card heading={t('system.card.connection', { defaultValue: 'Connection' })}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.reachability', { defaultValue: 'Reachability' })}</dt>
              <dd>
                {!connectivity.checked ? (
                  <Badge text={t('system.checking', { defaultValue: 'Checking…' })} color="secondary" />
                ) : connectivity.serverReachable ? (
                  <Badge text={t('system.reachable', { defaultValue: 'Reachable' })} color="success" />
                ) : (
                  <Badge text={t('system.unreachable', { defaultValue: 'Unreachable' })} color="error" />
                )}
              </dd>
            </div>
            <div>
              <dt>{t('system.lastChecked', { defaultValue: 'Last checked' })}</dt>
              <dd>{formatTimestamp(connectivity.lastChecked, { relative: true })}</dd>
            </div>
            <div>
              <dt>{t('system.browser', { defaultValue: 'Browser' })}</dt>
              <dd>
                {connectivity.isOnline
                  ? t('system.online', { defaultValue: 'Online' })
                  : t('system.offline', { defaultValue: 'Offline' })}
              </dd>
            </div>
          </dl>
          <Button
            variant="secondary"
            size="sm"
            loading={checking}
            onClick={() => void check()}
            className={styles.button}
          >
            {t('system.checkNow', { defaultValue: 'Check now' })}
          </Button>
        </Card>

        <Card heading={t('system.card.agent', { defaultValue: 'Android agent' })}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.latestRelease', { defaultValue: 'Latest release' })}</dt>
              <dd>{latest?.version ? `v${latest.version.replace(/^v/, '')}` : '—'}</dd>
            </div>
            <div>
              <dt>{t('system.published', { defaultValue: 'Published' })}</dt>
              <dd>{latest?.releaseDate ? formatTimestamp(latest.releaseDate.getTime()) : '—'}</dd>
            </div>
            <div>
              <dt>{t('system.releaseType', { defaultValue: 'Release type' })}</dt>
              <dd>{latest?.releaseType ?? '—'}</dd>
            </div>
            <div>
              <dt>{t('system.sync', { defaultValue: 'Sync' })}</dt>
              <dd>
                {sync ? (
                  <Badge
                    text={sync.status}
                    color={
                      sync.status === 'error' ? 'error' : sync.status === 'synced' ? 'success' : 'secondary'
                    }
                  />
                ) : (
                  '—'
                )}
              </dd>
            </div>
            <div>
              <dt>{t('system.lastSynced', { defaultValue: 'Last synced' })}</dt>
              <dd>
                {sync?.lastSyncAt ? formatTimestamp(sync.lastSyncAt.getTime(), { relative: true }) : '—'}
              </dd>
            </div>
          </dl>
          <Link to="/app/updates" className={styles.action}>
            {t('system.openUpdates', { defaultValue: 'Open Updates' })}
          </Link>
        </Card>

        <Card heading={t('system.card.admins', { defaultValue: 'Instance admins' })}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.activeAdmins', { defaultValue: 'Active admins' })}</dt>
              <dd>{admins.isLoading ? '…' : activeAdmins}</dd>
            </div>
            <div>
              <dt>{t('system.viewersAndAdmins', { defaultValue: 'Viewers and admins' })}</dt>
              <dd>{admins.isLoading ? '…' : admins.users.length}</dd>
            </div>
          </dl>
          <Link to="/app/admin/instance-admins" className={styles.action}>
            {t('system.manageAdmins', { defaultValue: 'Manage instance admins' })}
          </Link>
        </Card>

        <Card heading={t('system.card.diagnostics', { defaultValue: 'Diagnostics' })}>
          <p className={styles.note}>
            {t('system.diagnosticsNote', {
              defaultValue:
                'The support bundle carries the runtime, schema level and row counts for a bug report. It is downloadable by instance admins.',
            })}
          </p>
          <a href={SUPPORT_BUNDLE_URL} className={styles.action} download>
            {t('system.downloadBundle', { defaultValue: 'Download support bundle' })}
          </a>
        </Card>

        <Card heading={t('system.metrics.title', { defaultValue: 'Runtime metrics' })} className={styles.wide}>
          <dl className={styles.facts}>
            <div>
              <dt>{t('system.metrics.websocketConnections', { defaultValue: 'WebSocket connections' })}</dt>
              <dd>
                {formatNumber(metrics.data?.limits?.ws_connections)} /{' '}
                {formatNumber(metrics.data?.limits?.ws_max_connections)}
              </dd>
            </div>
            <div>
              <dt>{t('system.metrics.goroutines', { defaultValue: 'Goroutines' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.ws_goroutines)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.telemetryPersisted', { defaultValue: 'Telemetry persisted' })}</dt>
              <dd>{formatNumber(metrics.data?.telemetry?.persisted)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.telemetryDropped', { defaultValue: 'Telemetry dropped' })}</dt>
              <dd>{formatNumber(metrics.data?.telemetry?.dropped)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.ingestQueue', { defaultValue: 'Ingest queue' })}</dt>
              <dd>{formatNumber(metrics.data?.telemetry?.queue_depth)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.writeErrors', { defaultValue: 'Write errors' })}</dt>
              <dd>{formatNumber(metrics.data?.telemetry?.write_errors)}</dd>
            </div>
          </dl>

          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th>{t('system.metrics.shard', { defaultValue: 'Shard' })}</th>
                  <th>{t('system.metrics.up', { defaultValue: 'Up' })}</th>
                  <th>{t('system.metrics.breaker', { defaultValue: 'Breaker' })}</th>
                  <th>{t('system.metrics.queue', { defaultValue: 'Queue' })}</th>
                  <th>{t('system.metrics.persisted', { defaultValue: 'Persisted' })}</th>
                  <th>{t('system.metrics.dropped', { defaultValue: 'Dropped' })}</th>
                  <th>{t('system.metrics.flush', { defaultValue: 'Flush' })}</th>
                  <th>{t('system.metrics.write', { defaultValue: 'Write' })}</th>
                </tr>
              </thead>
              <tbody>
                {(metrics.data?.shards ?? []).map((shard) => (
                  <tr key={shard.shard}>
                    <td>{shard.shard}</td>
                    <td>
                      <Badge
                        text={
                          shard.up
                            ? t('system.metrics.up', { defaultValue: 'Up' })
                            : t('system.metrics.down', { defaultValue: 'Down' })
                        }
                        color={shard.up ? 'success' : 'error'}
                      />
                    </td>
                    <td>{shard.breaker ?? '—'}</td>
                    <td>{formatNumber(shard.queue_depth)}</td>
                    <td>{formatNumber(shard.persisted)}</td>
                    <td>{formatNumber(shard.dropped)}</td>
                    <td>{formatSeconds(shard.flush_seconds)}</td>
                    <td>{formatSeconds(shard.write_seconds)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <dl className={styles.facts}>
            <div>
              <dt>{t('system.metrics.fileDescriptors', { defaultValue: 'File descriptors' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.fd_limit)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.listenBacklog', { defaultValue: 'Listen backlog' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.somaxconn)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.memory', { defaultValue: 'Memory' })}</dt>
              <dd>{formatBytes(metrics.data?.limits?.memory_bytes)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.cpus', { defaultValue: 'CPUs' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.cpus)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.authConcurrency', { defaultValue: 'Auth concurrency' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.auth_max_concurrent)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.fanoutWorkers', { defaultValue: 'Fan-out workers' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.subscription_workers)}</dd>
            </div>
            <div>
              <dt>{t('system.metrics.terminalSessionsMax', { defaultValue: 'Terminal sessions max' })}</dt>
              <dd>{formatNumber(metrics.data?.limits?.pty_max_sessions)}</dd>
            </div>
          </dl>

          <p className={styles.note}>
            {t('system.metrics.note', {
              defaultValue:
                'Live snapshot, refreshed every 5 seconds. The Prometheus scrape endpoint remains available to operators.',
            })}
          </p>
        </Card>
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
  }),
  facts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1.5),
    margin: 0,
    '& dt': {
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
    },
    '& dd': {
      margin: `${theme.spacing(0.5)} 0 0`,
      color: theme.colors.text.primary,
      fontSize: theme.typography.base.fontSize,
      overflowWrap: 'anywhere',
    },
    '& a': { color: theme.colors.primary.text, textDecoration: 'none' },
    '& a:hover': { textDecoration: 'underline' },
  }),
  note: css({
    margin: `${theme.spacing(2)} 0 0`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.6,
  }),
  wide: css({ gridColumn: '1 / -1' }),
  tableWrap: css({ marginTop: theme.spacing(2), overflowX: 'auto' }),
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    '& th, & td': {
      padding: `${theme.spacing(0.75)} ${theme.spacing(1)}`,
      borderBottom: `1px solid ${theme.colors.border.medium}`,
      textAlign: 'left',
      fontSize: theme.typography.sm.fontSize,
      whiteSpace: 'nowrap',
    },
    '& th': {
      color: theme.colors.text.secondary,
      fontWeight: theme.typography.fontWeightMedium,
    },
    '& td': { color: theme.colors.text.primary },
  }),
  button: css({ marginTop: theme.spacing(2) }),
  action: css({
    display: 'inline-block',
    marginTop: theme.spacing(2),
    color: theme.colors.primary.text,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
});
