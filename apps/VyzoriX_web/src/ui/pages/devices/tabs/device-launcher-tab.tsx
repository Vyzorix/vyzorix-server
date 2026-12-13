import { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import {
  Badge,
  Button,
  Icon,
  IconButton,
  Input,
  LoadingPlaceholder,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useLocalMode } from '@/hooks/terminal/use-local-mode';
import { LOCAL_ORIGIN, LOCAL_PORT } from '@/lib/terminal/local-mode';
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
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { DeviceCard } from '../device-detail/overview/device-card';

export interface DeviceLauncherTabProps {
  imei: string;
}

const FILTERS: Array<{ value: string; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'user', label: 'User' },
  { value: 'system', label: 'System' },
];

function monogram(app: LauncherApp): string {
  const source = (app.label || app.packageName).trim();
  const words = source.split(/[\s._-]+/).filter(Boolean);
  if (words.length >= 2) {
    const first = words[0]?.[0] ?? '';
    const second = words[1]?.[0] ?? '';
    const initials = (first + second).toUpperCase();
    if (initials !== '') return initials;
  }
  return source.slice(0, 2).toUpperCase() || '?';
}

export function DeviceLauncherTab({ imei }: DeviceLauncherTabProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();
  const capabilities = useCapabilities();
  const [localRefresh, setLocalRefresh] = useState(0);
  const mode = useLocalMode(imei, true, undefined, localRefresh);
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

  const copy = (value: string, label: string) => {
    void navigator.clipboard.writeText(value);
    notifySuccess(`${label} copied`);
  };

  if (mode === 'probing') {
    return (
      <StatusSurface
        illustration="resources"
        tone="progress"
        title="Checking for local mode"
        detail={`Looking for the device bridge on ${LOCAL_ORIGIN}…`}
      />
    );
  }

  if (mode !== 'local') {
    return (
      <StatusSurface
        illustration="resources"
        tone="progress"
        title="Local mode is not available yet"
        detail={
          <>
            The launcher talks to the device over its loopback port. Check that the local bridge is
            running and that <code>127.0.0.1:{LOCAL_PORT}</code> answers from this machine, then open
            the terminal for remote work.
          </>
        }
        actions={
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <Button
              variant="primary"
              size="sm"
              onClick={() => void navigate({ to: '/app/terminal', search: { imei } as never })}
            >
              Open terminal
            </Button>
            <Button variant="secondary" size="sm" onClick={() => setLocalRefresh((value) => value + 1)}>
              Check again
            </Button>
          </div>
        }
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

  const toolbar = (
    <div className={styles.toolbar}>
      <Input
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        placeholder="Search label or package"
        aria-label="Search apps"
        prefix={<Icon name="search" size="xs" />}
        className={styles.search}
      />
      <div className={styles.segmented} role="group" aria-label="App filter">
        {FILTERS.map((option) => (
          <button
            key={option.value}
            type="button"
            className={styles.segment}
            data-active={filter === option.value}
            onClick={() => setFilter(option.value)}
          >
            {option.label}
          </button>
        ))}
      </div>
    </div>
  );

  return (
    <DeviceCard title="Launcher" actions={toolbar}>
      <div className={styles.summary}>
        <span className={styles.count}>
          {apps.data ? `${apps.data.count} of ${apps.data.totalAvailable} apps` : 'Reading packages…'}
          {apps.data?.truncated ? ' · list truncated' : ''}
        </span>
        <span className={styles.muted}>
          Open an app on the device, or pick a specific activity.
        </span>
      </div>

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

      {apps.isLoading ? <LoadingPlaceholder text="Reading packages…" /> : null}
      {apps.isError ? (
        <StatusSurface
          illustration="resources"
          tone="error"
          title="Could not read packages"
          detail={describeError(apps.error)}
        />
      ) : null}
      {!apps.isLoading && !apps.isError && rows.length === 0 ? (
        <EmptySurface
          illustration="browse"
          title="No apps match"
          detail={
            search.trim() === ''
              ? 'The device reported no packages for this filter.'
              : `Nothing matches “${search.trim()}”. Try a different label, package or filter.`
          }
        />
      ) : null}

      {rows.length > 0 ? (
        <div className={styles.grid}>
          {rows.map((app) => {
            const isOpen = expanded === app.packageName;
            return (
              <article key={app.packageName} className={styles.tile} data-open={isOpen}>
                <header className={styles.tileHead}>
                  <span className={styles.monogram} aria-hidden="true">
                    {monogram(app)}
                  </span>
                  <div className={styles.identity}>
                    <span className={styles.label} title={app.label || app.packageName}>
                      {app.label || app.packageName}
                    </span>
                    <span className={styles.package} title={app.packageName}>
                      {app.packageName}
                    </span>
                  </div>
                </header>

                <div className={styles.badges}>
                  <Badge text={app.versionName || 'no version'} color="secondary" />
                  {app.system ? <Badge text="system" color="info" /> : null}
                  {app.enabled ? null : <Badge text="disabled" color="warning" />}
                  {app.launchable ? null : <Badge text="not launchable" color="secondary" />}
                </div>

                <div className={styles.tileActions}>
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
                    onClick={() => setExpanded(isOpen ? null : app.packageName)}
                  >
                    {isOpen ? 'Hide activities' : 'Activities'}
                  </Button>
                  <IconButton
                    name="monitor"
                    aria-label={`Open ${app.label || app.packageName} on a virtual screen`}
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      void navigate({
                        to: '/app/launcher/screens',
                        search: { imei, package: app.packageName } as never,
                      })
                    }
                  />
                </div>

                {isOpen ? (
                  <div className={styles.detail}>
                    <div className={styles.detailRow}>
                      <span className={styles.detailLabel}>APK</span>
                      <span className={styles.path} title={app.sourceDir}>
                        {app.sourceDir}
                      </span>
                      <IconButton
                        name="copy"
                        aria-label="Copy APK path"
                        variant="secondary"
                        size="sm"
                        onClick={() => copy(app.sourceDir, 'APK path')}
                      />
                    </div>
                    <div className={styles.detailRow}>
                      <span className={styles.detailLabel}>Package</span>
                      <span className={styles.path}>{app.packageName}</span>
                      <IconButton
                        name="copy"
                        aria-label="Copy package name"
                        variant="secondary"
                        size="sm"
                        onClick={() => copy(app.packageName, 'Package name')}
                      />
                    </div>

                    <div className={styles.activities}>
                      {activities.isLoading ? (
                        <span className={styles.muted}>Reading activities…</span>
                      ) : null}
                      {activities.isError ? (
                        <span className={styles.error}>{describeError(activities.error)}</span>
                      ) : null}
                      {!activities.isLoading &&
                      !activities.isError &&
                      (activities.data?.activities ?? []).length === 0 ? (
                        <span className={styles.muted}>No activities reported.</span>
                      ) : null}
                      {(activities.data?.activities ?? []).map((activity) => (
                        <div key={activity.name} className={styles.activity}>
                          <div className={styles.activityIdentity}>
                            <span className={styles.activityName} title={activity.name}>
                              {activity.name}
                            </span>
                            <span className={styles.activityMeta}>
                              {activity.launcher ? 'launcher' : 'internal'}
                              {activity.exported ? ' · exported' : ' · not exported'}
                              {activity.rootOnly ? ' · needs root' : ''}
                              {activity.enabled ? '' : ' · disabled'}
                            </span>
                          </div>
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
                  </div>
                ) : null}
              </article>
            );
          })}
        </div>
      ) : null}
    </DeviceCard>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  search: css({ minWidth: 220 }),
  segmented: css({ display: 'inline-flex', gap: 2 }),
  segment: css({
    padding: `${theme.spacing(0.5)} ${theme.spacing(1.25)}`,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.sm,
    background: 'transparent',
    color: theme.colors.text.secondary,
    cursor: 'pointer',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    '&[data-active="true"]': {
      background: theme.colors.background.secondary,
      color: theme.colors.text.primary,
      borderColor: theme.colors.border.medium,
    },
    '&:focus-visible': {
      outline: 'none',
      boxShadow: `inset 0 0 0 1px ${theme.colors.primary.border}`,
    },
  }),
  summary: css({
    display: 'flex',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    flexWrap: 'wrap',
    marginBottom: theme.spacing(1),
  }),
  count: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    fontVariantNumeric: 'tabular-nums',
  }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))',
    gap: theme.spacing(1),
  }),
  tile: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    minWidth: 0,
    '&[data-open="true"]': { borderColor: theme.colors.primary.border },
  }),
  tileHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 0 }),
  monogram: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 36,
    height: 36,
    flexShrink: 0,
    borderRadius: theme.shape.radius.sm,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightBold,
    letterSpacing: '0.02em',
  }),
  identity: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
  label: css({
    color: theme.colors.text.primary,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  package: css({
    color: theme.colors.text.secondary,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  badges: css({ display: 'flex', flexWrap: 'wrap', gap: 4 }),
  tileActions: css({ display: 'flex', alignItems: 'center', gap: 4, flexWrap: 'wrap' }),
  detail: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    paddingTop: theme.spacing(1),
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
  detailRow: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 0 }),
  detailLabel: css({
    width: 56,
    flexShrink: 0,
    color: theme.colors.text.disabled,
    fontSize: theme.typography.sm.fontSize,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
  }),
  path: css({
    flex: 1,
    minWidth: 0,
    color: theme.colors.text.secondary,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  activities: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    marginTop: theme.spacing(0.5),
  }),
  activity: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    padding: `${theme.spacing(0.5)} 0`,
    borderTop: `1px solid ${theme.colors.border.weak}`,
    '&:first-of-type': { borderTop: 'none' },
  }),
  activityIdentity: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
  activityName: css({
    color: theme.colors.text.primary,
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  activityMeta: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  error: css({ color: theme.colors.error.text, fontSize: theme.typography.sm.fontSize }),
});
