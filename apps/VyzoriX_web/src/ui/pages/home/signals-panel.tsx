import { useState } from 'react';
import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useGetAlertsInstances, useGetAlertsSummary } from '@/generated-rq/alerts/alert-rules';
import { formatApkSize, useUpdateStatus } from '@/hooks/updates';
import { usePreferencesFormat } from '@/hooks/preferences';
import { HomeEmpty, HomeError, HomeLoading } from './home-empty';
import { HomePanel } from './home-panel';
import { HomeRow, HomeRowList, type HomeRowTone } from './home-row';

type SignalsTab = 'alerts' | 'updates';

function syncLabel(status?: string): string | undefined {
  switch (status) {
    case 'syncing':
      return 'Syncing';
    case 'synced':
      return 'Synced';
    case 'error':
      return 'Error';
    case 'idle':
      return 'Idle';
    default:
      return undefined;
  }
}

function syncSummary(
  sync: { status?: string; error?: string; lastSyncAt?: Date } | undefined,
  format: (ms: number) => string,
): string {
  if (!sync) return 'Waiting for the first check.';
  if (sync.status === 'error') return sync.error || 'The last sync failed.';
  if (sync.status === 'syncing') return 'Checking for new builds…';
  if (sync.lastSyncAt) return `Last checked ${format(sync.lastSyncAt.getTime())}`;

  return 'Waiting for the first check.';
}

function alertSubtitle(alert: {
  severity?: string;
  device_id?: string;
  labels?: Record<string, string>;
  value?: number;
}): string {
  const device = alert.labels?.device_id || alert.device_id;
  const severity = alert.severity ? alert.severity[0]?.toUpperCase() + alert.severity.slice(1) : 'Firing';
  const value = alert.value === undefined ? null : Number.isInteger(alert.value) ? String(alert.value) : alert.value.toFixed(2);

  return [severity, value, device].filter(Boolean).join(' · ');
}

function severityTone(severity?: string): HomeRowTone {
  switch (severity) {
    case 'critical':
    case 'major':
      return 'error';
    case 'minor':
    case 'warning':
      return 'warning';
    default:
      return 'muted';
  }
}

export function SignalsPanel({ canAlerts, canAssets }: { canAlerts: boolean; canAssets: boolean }) {
  const styles = useStyles2(getStyles);
  const format = usePreferencesFormat();
  const [tab, setTab] = useState<SignalsTab>(canAlerts ? 'alerts' : 'updates');

  const summary = useGetAlertsSummary({
    query: { enabled: canAlerts, refetchInterval: 30_000 },
  });
  const instances = useGetAlertsInstances(
    { state: 'firing' },
    { query: { enabled: canAlerts, refetchInterval: 30_000 } },
  );
  const updates = useUpdateStatus({ enabled: canAssets });

  const firing = (instances.data?.instances ?? []).slice(0, 5);
  const firingCount = summary.data?.firing ?? firing.length;

  const alertsContent = !canAlerts ? (
    <HomeEmpty topic="error-access" title="No access to alerts" />
  ) : instances.isLoading ? (
    <HomeLoading text="Checking alert state…" />
  ) : instances.isError ? (
    <HomeError title="Could not load alerts" onRetry={() => void instances.refetch()} />
  ) : firing.length === 0 ? (
    <HomeEmpty
      topic="telemetry"
      title="All clear"
      detail="No alert is firing across the estate."
    />
  ) : (
    <HomeRowList label="Firing alerts">
      {firing.map((alert, index) => (
        <HomeRow
          key={alert.id ?? `${alert.rule_name}-${index}`}
          tone={severityTone(alert.severity)}
          title={alert.rule_name || 'Alert'}
          subtitle={alertSubtitle(alert)}
          trailing={alert.since ? format.formatTimestamp(alert.since) : undefined}
        />
      ))}
      <HomeRow
        leading={<Icon name="bell" size="sm" />}
        title="Alert rules"
        subtitle={`${summary.data?.rules_enabled ?? 0} enabled · ${summary.data?.rules_disabled ?? 0} disabled`}
        trailing={summary.data?.last_evaluated_at ? `Checked ${format.formatTimestamp(summary.data.last_evaluated_at)}` : undefined}
      />
    </HomeRowList>
  );

  const latest = updates.data?.latest;
  const sync = updates.data?.sync;

  const updatesContent = !canAssets ? (
    <HomeEmpty topic="error-access" title="No access to updates" />
  ) : updates.isLoading ? (
    <HomeLoading text="Checking releases…" />
  ) : updates.isError ? (
    <HomeError title="Could not load updates" onRetry={() => void updates.refetch()} />
  ) : !latest ? (
    <HomeEmpty
      topic="updates"
      title="No agent release yet"
      detail="Upload a signed build and it appears here with its rollout state."
    />
  ) : (
    <HomeRowList label="Agent release">
      <HomeRow
        leading={<Icon name="box" size="sm" />}
        tone="online"
        title={`Agent ${latest.version}`}
        subtitle={[latest.releaseType, formatApkSize(latest.apkSize)].filter(Boolean).join(' · ')}
        trailing={format.formatTimestamp(latest.releaseDate.getTime())}
      />
      <HomeRow
        leading={<Icon name="refresh-cw" size="sm" />}
        tone={sync?.status === 'error' ? 'error' : 'muted'}
        title="Release sync"
        subtitle={syncSummary(sync, format.formatTimestamp)}
        trailing={syncLabel(sync?.status)}
      />
      {sync?.nextSyncAt ? (
        <HomeRow
          leading={<Icon name="clock" size="sm" />}
          title="Next check"
          subtitle={format.formatTimestamp(sync.nextSyncAt.getTime())}
        />
      ) : null}
    </HomeRowList>
  );

  return (
    <HomePanel
      title="Signals"
      active={tab}
      onChange={(next) => setTab(next === 'updates' ? 'updates' : 'alerts')}
      tabs={[
        ...(canAlerts
          ? [{ id: 'alerts', label: 'Alerts', count: firingCount || undefined, content: alertsContent }]
          : []),
        ...(canAssets
          ? [{ id: 'updates', label: 'Updates', content: updatesContent }]
          : []),
      ]}
      footer={
        tab === 'alerts' ? (
          <Link to="/app/alerts" className={styles.footerLink}>
            View alerts
            <Icon name="arrow-right" size="xs" />
          </Link>
        ) : (
          <Link to="/app/updates" className={styles.footerLink}>
            View updates
            <Icon name="arrow-right" size="xs" />
          </Link>
        )
      }
    />
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  footerLink: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.link,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
});
