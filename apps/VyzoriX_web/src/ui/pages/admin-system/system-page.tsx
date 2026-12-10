import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Badge, Button, Card, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { AppVersion } from '@/ui/components/shared/app-version';
import { useCapabilities } from '@/hooks/_shared';
import { useCheckConnectivity, useConnectivity } from '@/hooks/connectivity';
import { useInstanceAdmins, useInstanceSystem } from '@/hooks/instance';
import { useUpdateStatus } from '@/hooks/updates';

import { APP_VERSION } from '@/lib/app-version';
import { formatTimestamp } from '@/lib/preferences/format';

const RELEASES_URL = 'https://github.com/Vyzorix/vyzorix-server/releases';
const DOCS_URL = 'https://vyzorix.github.io/documentation/';
const SUPPORT_BUNDLE_URL = '/v1/instance/support-bundle';

function formatUptime(seconds: number | undefined): string {
  if (seconds === undefined) return '—';
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m`;
}

export function SystemPage() {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const connectivity = useConnectivity();
  const { check, checking } = useCheckConnectivity();
  const admins = useInstanceAdmins(capabilities.hasInstanceAccess);
  const updates = useUpdateStatus({ enabled: capabilities.hasInstanceAccess });
  const system = useInstanceSystem(capabilities.hasInstanceAccess);

  if (!capabilities.hasInstanceAccess) {
    return (
      <Page title="System" subTitle="What this deployment is running">
        <EmptySurface
          illustration="activity"
          title="Instance authority required"
          detail="This page reports deployment-wide build and runtime details. Your account does not hold instance authority, so it is not available."
        />
      </Page>
    );
  }

  const activeAdmins = admins.users.filter((user) => !user.disabled).length;
  const latest = updates.data?.latest;
  const sync = updates.data?.sync;

  return (
    <Page
      title="System"
      subTitle="What this deployment is running, what it can reach, and which agent release it ships."
    >
      <div className={styles.grid}>
        <Card heading="Console">
          <dl className={styles.facts}>
            <div>
              <dt>Version</dt>
              <dd>
                <AppVersion />
              </dd>
            </div>
            <div>
              <dt>Channel</dt>
              <dd>
                <Badge
                  text={APP_VERSION === 'dev' ? 'Development build' : 'Release'}
                  color={APP_VERSION === 'dev' ? 'warning' : 'success'}
                />
              </dd>
            </div>
            <div>
              <dt>Release notes</dt>
              <dd>
                <a href={RELEASES_URL} rel="noreferrer">
                  Tagged releases
                </a>
              </dd>
            </div>
            <div>
              <dt>Documentation</dt>
              <dd>
                <a href={DOCS_URL} rel="noreferrer">
                  vyzorix.github.io/documentation
                </a>
              </dd>
            </div>
          </dl>
          <p className={styles.note}>
            The version is baked in at build time from the git tag, so a bug report can name the
            exact release.
          </p>
        </Card>

        <Card heading="Server">
          <dl className={styles.facts}>
            <div>
              <dt>API version</dt>
              <dd>{system.data?.version ?? '—'}</dd>
            </div>
            <div>
              <dt>Uptime</dt>
              <dd>{formatUptime(system.data?.uptime_seconds)}</dd>
            </div>
            <div>
              <dt>Go runtime</dt>
              <dd>{system.data?.go_version ?? '—'}</dd>
            </div>
            <div>
              <dt>Database</dt>
              <dd>{system.data?.database ?? '—'}</dd>
            </div>
            <div>
              <dt>Schema</dt>
              <dd>{system.data?.schema_version ?? '—'}</dd>
            </div>
            <div>
              <dt>Devices</dt>
              <dd>{system.data?.device_count ?? '—'}</dd>
            </div>
            <div>
              <dt>Organisations</dt>
              <dd>{system.data?.org_count ?? '—'}</dd>
            </div>
            <div>
              <dt>Users</dt>
              <dd>{system.data?.user_count ?? '—'}</dd>
            </div>
          </dl>
          <p className={styles.note}>
            Reported by the API for this deployment. Counts include only active organisations.
          </p>
        </Card>

        <Card heading="Connection">
          <dl className={styles.facts}>
            <div>
              <dt>Reachability</dt>
              <dd>
                {!connectivity.checked ? (
                  <Badge text="Checking…" color="secondary" />
                ) : connectivity.serverReachable ? (
                  <Badge text="Reachable" color="success" />
                ) : (
                  <Badge text="Unreachable" color="error" />
                )}
              </dd>
            </div>
            <div>
              <dt>Last checked</dt>
              <dd>{formatTimestamp(connectivity.lastChecked, { relative: true })}</dd>
            </div>
            <div>
              <dt>Browser</dt>
              <dd>{connectivity.isOnline ? 'Online' : 'Offline'}</dd>
            </div>
          </dl>
          <Button
            variant="secondary"
            size="sm"
            loading={checking}
            onClick={() => void check()}
            className={styles.button}
          >
            Check now
          </Button>
        </Card>

        <Card heading="Android agent">
          <dl className={styles.facts}>
            <div>
              <dt>Latest release</dt>
              <dd>{latest?.version ? `v${latest.version.replace(/^v/, '')}` : '—'}</dd>
            </div>
            <div>
              <dt>Published</dt>
              <dd>{latest?.releaseDate ? formatTimestamp(latest.releaseDate.getTime()) : '—'}</dd>
            </div>
            <div>
              <dt>Release type</dt>
              <dd>{latest?.releaseType ?? '—'}</dd>
            </div>
            <div>
              <dt>Sync</dt>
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
              <dt>Last synced</dt>
              <dd>
                {sync?.lastSyncAt ? formatTimestamp(sync.lastSyncAt.getTime(), { relative: true }) : '—'}
              </dd>
            </div>
          </dl>
          <Link to="/app/updates" className={styles.action}>
            Open Updates
          </Link>
        </Card>

        <Card heading="Instance admins">
          <dl className={styles.facts}>
            <div>
              <dt>Active admins</dt>
              <dd>{admins.isLoading ? '…' : activeAdmins}</dd>
            </div>
            <div>
              <dt>Viewers and admins</dt>
              <dd>{admins.isLoading ? '…' : admins.users.length}</dd>
            </div>
          </dl>
          <Link to="/app/admin/instance-admins" className={styles.action}>
            Manage instance admins
          </Link>
        </Card>

        <Card heading="Diagnostics">
          <p className={styles.note}>
            The support bundle carries the runtime, schema level and row counts for a bug report.
            It is downloadable by instance admins.
          </p>
          <a href={SUPPORT_BUNDLE_URL} className={styles.action} download>
            Download support bundle
          </a>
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
