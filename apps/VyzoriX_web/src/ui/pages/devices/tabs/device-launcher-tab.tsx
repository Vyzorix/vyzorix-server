import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useLocalMode } from '@/hooks/terminal/use-local-mode';
import {
  useAppActivities,
  useLauncherApps,
  useLaunchApp,
  type LauncherApp,
} from '@/hooks/screens/use-launcher';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { DocHint } from '@/ui/components/shared/doc-hint';
import { DOCS_LAUNCHER } from '@/lib/docs';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { DeviceCard } from '../device-detail/overview/device-card';

export interface DeviceLauncherTabProps {
  imei: string;
}

export function DeviceLauncherTab({ imei }: DeviceLauncherTabProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const capabilities = useCapabilities();
  const mode = useLocalMode(imei, true);
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('all');
  const [expanded, setExpanded] = useState<string | null>(null);

  const canRead = capabilities.canSurface('launcher', 'read');
  const canWrite = capabilities.canSurface('launcher', 'write');
  const enabled = mode === 'local' && canRead;
  const apps = useLauncherApps(imei, enabled, search, filter);
  const activities = useAppActivities(imei, expanded);
  const launch = useLaunchApp(imei);

  const rows = useMemo(() => apps.data?.packages ?? [], [apps.data]);

  const open = (app: LauncherApp, activity?: string) => {
    launch.mutate(
      { package: app.packageName, ...(activity ? { activity } : {}) },
      {
        onSuccess: (result) => {
          if (result.result === 'pending_user') {
            notifySuccess('Sent to the device — tap the notification to open it.');
          } else {
            notifySuccess(`Launched ${app.label || app.packageName}.`);
          }
        },
        onError: (error) => notifyError(describeError(error)),
      },
    );
  };

  if (mode !== 'local') {
    return (
      <StatusSurface
        illustration="resources"
        tone="progress"
        title="Local mode is required"
        detail="The launcher talks to the device over its loopback port. Open this device from the same machine, or use the terminal for remote work."
      />
    );
  }

  if (!canRead) {
    return (
      <StatusSurface
        illustration="resources"
        tone="warning"
        title="Launcher is not available"
        detail="Your role does not include the launcher capability on this device."
      />
    );
  }

  return (
    <DeviceCard
      title="Launcher"
      actions={
        <div className={styles.toolbar}>
          <input
            className={styles.search}
            placeholder="Search label or package"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <select
            className={styles.select}
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
          >
            <option value="all">All apps</option>
            <option value="user">User apps</option>
            <option value="system">System apps</option>
          </select>
          <span className={styles.count}>
            {apps.data ? `${apps.data.count} / ${apps.data.totalAvailable}` : '…'}
          </span>
        </div>
      }
    >
      <DocHint
        href={DOCS_LAUNCHER}
        label="Read the launcher and screens guide"
        newUser="New here? This lists every app installed on the device. Open one on the phone, choose a specific activity, or send it to a virtual screen."
        returning={[
          'Welcome back. Pick an app, or open one on a virtual screen.',
          'Pick up where you left off: search, then Open or Open on screen.',
        ]}
        familiar={['Reference: open an app, choose an activity, or open it on a screen.']}
      >
        This lists every app installed on the device. Open one on the phone, choose a specific
        activity, or send it to a virtual screen.
      </DocHint>

      {apps.isLoading ? <p className={styles.muted}>Reading packages…</p> : null}
      {apps.isError ? (
        <p className={styles.error}>{describeError(apps.error)}</p>
      ) : null}
      {!apps.isLoading && !apps.isError && rows.length === 0 ? (
        <p className={styles.muted}>No packages match.</p>
      ) : null}

      <ul className={styles.list}>
        {rows.map((app) => (
          <li key={app.packageName} className={styles.row}>
            <div className={styles.identity}>
              <span className={styles.label}>{app.label || app.packageName}</span>
              <span className={styles.package}>{app.packageName}</span>
              <span className={styles.meta}>
                {app.versionName || '—'}
                {app.system ? ' · system' : ''}
                {app.enabled ? '' : ' · disabled'}
              </span>
              <span className={styles.path} title={app.sourceDir}>
                {app.sourceDir}
              </span>
            </div>
            <div className={styles.actions}>
              <Button
                size="sm"
                variant="primary"
                disabled={!canWrite || !app.launchable || launch.isPending}
                onClick={() => open(app)}
              >
                Open
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setExpanded(expanded === app.packageName ? null : app.packageName)}
              >
                Activities
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  void navigator.clipboard.writeText(app.packageName);
                  notifySuccess('Package name copied.');
                }}
              >
                Copy package
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  void navigator.clipboard.writeText(app.sourceDir);
                  notifySuccess('APK path copied.');
                }}
              >
                Copy APK path
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() =>
                  void navigate({
                    to: '/app/launcher/screens',
                    search: { imei, package: app.packageName } as never,
                  })
                }
              >
                Open on screen
              </Button>
            </div>

            {expanded === app.packageName ? (
              <div className={styles.activities}>
                {activities.isLoading ? <span className={styles.muted}>Reading activities…</span> : null}
                {activities.isError ? (
                  <span className={styles.error}>{describeError(activities.error)}</span>
                ) : null}
                {(activities.data?.activities ?? []).map((activity) => (
                  <div key={activity.name} className={styles.activity}>
                    <span className={styles.activityName}>{activity.name}</span>
                    <span className={styles.meta}>
                      {activity.launcher ? 'launcher · ' : ''}
                      {activity.exported ? 'exported' : 'not exported'}
                      {activity.rootOnly ? ' · needs root' : ''}
                      {activity.enabled ? '' : ' · disabled'}
                    </span>
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={!canWrite || !activity.launchable || launch.isPending}
                      onClick={() => open(app, activity.name)}
                    >
                      Open
                    </Button>
                  </div>
                ))}
              </div>
            ) : null}
          </li>
        ))}
      </ul>
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  toolbar: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center' }),
  search: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.md,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
    minWidth: 220,
  }),
  select: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.md,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.primary,
  }),
  count: css({ color: theme.colors.text.secondary, fontSize: 12 }),
  list: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column' }),
  row: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
  identity: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.75), alignItems: 'baseline' }),
  label: css({ fontWeight: 600 }),
  package: css({ fontFamily: 'monospace', fontSize: 12, color: theme.colors.text.secondary }),
  meta: css({ fontSize: 12, color: theme.colors.text.secondary }),
  path: css({
    fontFamily: 'monospace',
    fontSize: 11,
    color: theme.colors.text.secondary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    maxWidth: '100%',
  }),
  actions: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5) }),
  activities: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    padding: theme.spacing(1),
    borderRadius: theme.shape.radius.md,
    background: theme.colors.background.secondary,
  }),
  activity: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  activityName: css({ fontFamily: 'monospace', fontSize: 12, flex: 1 }),
  muted: css({ color: theme.colors.text.secondary }),
  error: css({ color: theme.colors.error.text }),
});
