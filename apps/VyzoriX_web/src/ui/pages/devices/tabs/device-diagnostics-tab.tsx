import { css } from '@emotion/css';
import { LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useDeviceInspection, useDeviceTimeline } from '@/hooks/diagnostics/use-diagnostics';
import { usePreferencesFormat } from '@/hooks/preferences';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { DeviceCard } from '../device-detail/overview/device-card';
import { DeviceMetaRow } from '../device-detail/overview/device-meta-row';

export interface DeviceDiagnosticsTabProps {
  imei: string;
}

export function DeviceDiagnosticsTab({ imei }: DeviceDiagnosticsTabProps) {
  const styles = useStyles2(getStyles);
  const { formatTimestamp, formatBytes } = usePreferencesFormat();
  const bytes = (value?: number) => (value === undefined ? '—' : formatBytes(value));
  const inspection = useDeviceInspection(imei);
  const timeline = useDeviceTimeline(imei, { limit: 50 });
  const data = inspection.data;

  return (
    <div className={styles.stack}>
      <DeviceCard title="Inspector">
        {inspection.isLoading ? <LoadingPlaceholder text="Inspecting device…" /> : null}
        {inspection.isError ? (
          <ApiErrorSurface
            title="Could not inspect the device"
            error={inspection.error}
            onRetry={() => void inspection.refetch()}
          />
        ) : null}
        {data ? (
          <div className={styles.sections}>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Identity</h3>
              <DeviceMetaRow label="IMEI" value={data.identity.imei || '—'} />
              <DeviceMetaRow label="Name" value={data.identity.deviceName || '—'} />
              <DeviceMetaRow label="Model" value={data.identity.model || '—'} />
              <DeviceMetaRow label="Manufacturer" value={data.identity.manufacturer || '—'} />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Software</h3>
              <DeviceMetaRow label="OS" value={data.software.osVersion || '—'} />
              <DeviceMetaRow label="App" value={data.software.appVersion || '—'} />
              <DeviceMetaRow label="Patch" value={data.software.securityPatch || '—'} />
              <DeviceMetaRow label="Build" value={data.software.buildId || '—'} />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Registration</h3>
              <DeviceMetaRow label="Status" value={data.registration.status || '—'} />
              <DeviceMetaRow
                label="Registered"
                value={data.registration.registeredAt ? formatTimestamp(data.registration.registeredAt.getTime()) : '—'}
              />
              <DeviceMetaRow label="FCM token" value={data.registration.fcmTokenValid ? 'Valid' : 'Invalid'} />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Connection</h3>
              <DeviceMetaRow label="Live" value={data.online ? 'Online' : 'Offline'} />
              <DeviceMetaRow label="WebSocket" value={data.connection.webSocketStatus} />
              <DeviceMetaRow label="FCM" value={data.connection.fcmStatus} />
              <DeviceMetaRow
                label="Last seen"
                value={data.connection.lastSeen ? formatTimestamp(data.connection.lastSeen.getTime()) : '—'}
              />
              <DeviceMetaRow label="IP" value={data.connection.clientIp || '—'} />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Telemetry</h3>
              <DeviceMetaRow label="Frames today" value={data.telemetry.framesToday} />
              <DeviceMetaRow label="Sessions today" value={data.telemetry.sessionsToday} />
              <DeviceMetaRow
                label="Avg latency"
                value={data.telemetry.avgLatencyMs !== undefined ? `${data.telemetry.avgLatencyMs} ms` : '—'}
              />
              <DeviceMetaRow
                label="Bytes today"
                value={data.telemetry.totalBytesToday !== undefined ? bytes(data.telemetry.totalBytesToday) : '—'}
              />
            </div>
          </div>
        ) : null}
      </DeviceCard>

      {data?.performance ? (
        <DeviceCard title="Performance">
          <div className={styles.sections}>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Risk</h3>
              <DeviceMetaRow label="Tier" value={data.performance.riskTier || '—'} />
              <DeviceMetaRow
                label="Score"
                value={data.performance.riskScore !== undefined ? String(data.performance.riskScore) : '—'}
              />
              <DeviceMetaRow
                label="GPU"
                value={
                  data.performance.gpuAvailable
                    ? `${(data.performance.gpuPercent ?? 0).toFixed(1)}%`
                    : 'Unavailable'
                }
              />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>CPU & memory</h3>
              <DeviceMetaRow label="CPU" value={percent(data.performance.cpuPercent)} />
              <DeviceMetaRow label="Cores" value={number(data.performance.cpuCores)} />
              <DeviceMetaRow
                label="Load"
                value={`${number(data.performance.load1)} / ${number(data.performance.load5)} / ${number(data.performance.load15)}`}
              />
              <DeviceMetaRow label="Memory" value={percent(data.performance.memoryPercent)} />
              <DeviceMetaRow
                label="Memory used"
                value={bytesPair(data.performance.memoryUsedBytes, data.performance.memoryTotalBytes, formatBytes)}
              />
              <DeviceMetaRow label="App heap" value={percent(data.performance.appHeapPercent)} />
              <DeviceMetaRow
                label="Native heap"
                value={bytes(data.performance.nativeHeapUsedBytes)}
              />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Battery & thermal</h3>
              <DeviceMetaRow label="Battery" value={percent(data.performance.batteryLevel)} />
              <DeviceMetaRow
                label="Charging"
                value={booleanLabel(data.performance.batteryCharging)}
              />
              <DeviceMetaRow
                label="Battery temp"
                value={temperature(data.performance.batteryTempC)}
              />
              <DeviceMetaRow label="Health" value={data.performance.batteryHealth || '—'} />
              <DeviceMetaRow
                label="Thermal status"
                value={thermalStatusLabel(data.performance.thermalStatus)}
              />
              <DeviceMetaRow
                label="Headroom"
                value={
                  data.performance.thermalHeadroom !== undefined
                    ? data.performance.thermalHeadroom.toFixed(2)
                    : '—'
                }
              />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Network & storage</h3>
              <DeviceMetaRow
                label="Network"
                value={
                  data.performance.networkConnected
                    ? data.performance.networkTransports || 'Connected'
                    : 'Disconnected'
                }
              />
              <DeviceMetaRow
                label="Throughput"
                value={bytesPair(data.performance.networkRxBps, data.performance.networkTxBps, (v) =>
                  v === undefined ? '—' : `${v} B/s`,
                )}
              />
              <DeviceMetaRow
                label="Utilisation"
                value={percent(data.performance.networkUtilizationPercent)}
              />
              <DeviceMetaRow
                label="Storage"
                value={bytesPair(
                  data.performance.storageDataFreeBytes,
                  data.performance.storageDataTotalBytes,
                  formatBytes,
                )}
              />
              <DeviceMetaRow
                label="Container net"
                value={
                  data.performance.containerNetworkAvailable
                    ? bytesPair(data.performance.containerRxBps, data.performance.containerTxBps, (v) =>
                        v === undefined ? '—' : `${v} B/s`,
                      )
                    : 'Unavailable'
                }
              />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Agent health</h3>
              <DeviceMetaRow label="GC time" value={millis(data.performance.gcTimeMs)} />
              <DeviceMetaRow label="GC count" value={number(data.performance.gcCount)} />
              <DeviceMetaRow label="PSS" value={bytes(data.performance.pssBytes)} />
              <DeviceMetaRow label="RSS" value={bytes(data.performance.rssBytes)} />
              <DeviceMetaRow label="Threads" value={number(data.performance.threadCount)} />
              <DeviceMetaRow
                label="Power save"
                value={booleanLabel(data.performance.powerSaveMode)}
              />
              <DeviceMetaRow label="Idle" value={booleanLabel(data.performance.deviceIdleMode)} />
            </div>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Posture & availability</h3>
              <DeviceMetaRow label="Emulator" value={booleanLabel(data.performance.emulator)} />
              <DeviceMetaRow label="Rooted" value={booleanLabel(data.performance.rootDetected)} />
              <DeviceMetaRow label="Locked" value={booleanLabel(data.performance.deviceLocked)} />
              <DeviceMetaRow
                label="SELinux"
                value={
                  data.performance.selinuxAvailable
                    ? booleanLabel(data.performance.selinuxEnforcing)
                    : 'Unavailable'
                }
              />
              <DeviceMetaRow
                label="CPU metrics"
                value={data.performance.cpuAvailable ? 'Available' : 'Blocked'}
              />
            </div>
          </div>
        </DeviceCard>
      ) : data ? (
        <DeviceCard title="Performance">
          <StatusSurface
            icon="wifi-off"
            tone="warning"
            title="Live metrics unavailable"
            detail="Wi-Fi, memory, CPU and posture are read from the device while it is connected. They are not shown from the last stored sample."
          />
        </DeviceCard>
      ) : null}

      {data && (data.recommendations ?? []).length > 0 ? (
        <DeviceCard title="Recommendations">
          <ul className={styles.recommendations}>
            {(data.recommendations ?? []).map((rec) => (
              <li key={`${rec.code}-${rec.title}`} className={styles.recommendation}>
                <div className={styles.recommendationHead}>
                  <Tag name={rec.severity ?? 'info'} />
                  <span className={styles.recommendationTitle}>{rec.title}</span>
                </div>
                <p className={styles.recommendationDetail}>{rec.detail}</p>
                {(rec.actions ?? []).length > 0 ? (
                  <div className={styles.recommendationActions}>
                    {(rec.actions ?? []).map((action) => (
                      <span key={action} className={styles.actionChip}>
                        {action.replace(/_/g, ' ')}
                      </span>
                    ))}
                  </div>
                ) : null}
                {rec.code ? <span className={styles.recommendationCode}>{rec.code}</span> : null}
              </li>
            ))}
          </ul>
        </DeviceCard>
      ) : null}

      <DeviceCard title="Timeline">
        {timeline.isLoading ? <LoadingPlaceholder text="Loading timeline…" /> : null}
        {timeline.isError ? (
          <ApiErrorSurface
            title="Could not load the timeline"
            error={timeline.error}
            onRetry={() => void timeline.refetch()}
          />
        ) : null}
        {(timeline.data?.events ?? []).length > 0 ? (
          <ol className={styles.timeline}>
            {(timeline.data?.events ?? []).map((event) => (
              <li key={event.id} className={styles.timelineItem}>
                <Tag name={event.type} />
                <span className={styles.timelineTime}>{formatTimestamp(event.timestamp.getTime())}</span>
              </li>
            ))}
          </ol>
        ) : null}
        {!timeline.isLoading && !timeline.isError && (timeline.data?.events ?? []).length === 0 ? (
          <span className={styles.muted}>No timeline events yet.</span>
        ) : null}
      </DeviceCard>
    </div>
  );
}

const THERMAL_STATUS: Record<number, string> = {
  0: 'None',
  1: 'Light',
  2: 'Moderate',
  3: 'Severe',
  4: 'Critical',
  5: 'Emergency',
  6: 'Shutdown',
};

function percent(value?: number): string {
  return value === undefined ? '—' : `${value.toFixed(1)}%`;
}

function number(value?: number): string {
  return value === undefined ? '—' : String(value);
}

function booleanLabel(value?: boolean): string {
  return value === undefined ? '—' : value ? 'Yes' : 'No';
}

function temperature(value?: number): string {
  return value === undefined ? '—' : `${value.toFixed(1)}°C`;
}

function millis(value?: number): string {
  return value === undefined ? '—' : `${value} ms`;
}

function bytesPair(
  a: number | undefined,
  b: number | undefined,
  format: (value: number) => string,
): string {
  const left = a === undefined ? '—' : format(a);
  const right = b === undefined ? '—' : format(b);
  return `${left} / ${right}`;
}

function thermalStatusLabel(status?: number): string {
  if (status === undefined) return '—';
  return THERMAL_STATUS[status] ?? String(status);
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  sections: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
    gap: theme.spacing(2),
  }),
  section: css({ display: 'flex', flexDirection: 'column', gap: 6 }),
  sectionTitle: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
  }),
  timeline: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 8 }),
  timelineItem: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  timelineTime: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  recommendations: css({ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  recommendation: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 6,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.secondary,
  }),
  recommendationHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  recommendationTitle: css({ fontSize: theme.typography.sm.fontSize, fontWeight: theme.typography.fontWeightMedium }),
  recommendationCode: css({
    color: theme.colors.text.disabled,
    fontSize: theme.typography.sm.fontSize,
    fontFamily: 'monospace',
  }),
  recommendationDetail: css({
    margin: 0,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.4,
  }),
  recommendationActions: css({ display: 'flex', gap: 6, flexWrap: 'wrap' }),
  actionChip: css({
    fontSize: theme.typography.sm.fontSize,
    padding: '2px 8px',
    borderRadius: 999,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    color: theme.colors.text.secondary,
    fontFamily: 'monospace',
  }),
});
