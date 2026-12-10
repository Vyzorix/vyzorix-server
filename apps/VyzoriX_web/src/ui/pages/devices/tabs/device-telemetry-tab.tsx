import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, ConfirmModal, LoadingPlaceholder, Tag, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { downloadText, toCsv } from '@/lib/download';
import { ArtSurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { usePreferencesFormat } from '@/hooks/preferences';
import {
  useLatestTelemetry,
  useTelemetryHistory,
  useTelemetryStats,
  useClearTelemetry,
} from '@/hooks/telemetry/use-telemetry';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { DeviceCard } from '../device-detail/overview/device-card';
import { DeviceMetaRow } from '../device-detail/overview/device-meta-row';

export interface DeviceTelemetryTabProps {
  imei: string;
  online?: boolean;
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

function thermalStatusLabel(status?: number): string {
  if (status === undefined) return '—';
  return THERMAL_STATUS[status] ?? String(status);
}

function freePercent(free?: number, total?: number): string {
  if (free === undefined || total === undefined || total <= 0) return '—';
  return `${((free * 100) / total).toFixed(1)}% free`;
}

function metric(value: { avg?: number; min?: number; max?: number } | undefined): string {
  if (!value) return '—';
  const n = (v?: number) => (v === undefined ? '—' : v.toFixed(1));
  return `avg ${n(value.avg)} · min ${n(value.min)} · max ${n(value.max)}`;
}

export function DeviceTelemetryTab({ imei, online = true }: DeviceTelemetryTabProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const { formatBytes } = usePreferencesFormat();
  const bytes = (value?: number) => (value === undefined ? '—' : formatBytes(value));
  const latest = useLatestTelemetry(imei);
  const stats = useTelemetryStats(imei);
  const history = useTelemetryHistory(imei, { limit: 50 });
  const entries = history.data?.entries ?? [];
  const sample = latest.data;
  const [clearOpen, setClearOpen] = useState(false);
  const clear = useClearTelemetry();

  const exportHistory = (format: 'json' | 'csv') => {
    if (entries.length === 0) return;
    const stamp = new Date().toISOString().slice(0, 10);
    if (format === 'csv') {
      const rows: (string | number | undefined)[][] = [
        ['received_at', 'risk_score', 'risk_tier', 'cpu_percent', 'memory_percent', 'battery_level', 'network_utilization_percent', 'storage_data_free_bytes', 'storage_data_total_bytes', 'thermal_status'],
      ];
      for (const entry of entries) {
        rows.push([
          entry.receivedAt, entry.riskScore, entry.riskTier, entry.cpuPercent,
          entry.memoryPercent, entry.batteryLevel, entry.networkUtilizationPercent,
          entry.storageDataFreeBytes, entry.storageDataTotalBytes, entry.thermalStatus,
        ]);
      }
      downloadText(`telemetry-${imei}-${stamp}.csv`, toCsv(rows), 'text/csv');
      return;
    }
    downloadText(`telemetry-${imei}-${stamp}.json`, JSON.stringify(entries, null, 2), 'application/json');
  };

  return (
    <div className={styles.stack}>
      <DeviceCard title="Latest sample">
        {latest.isLoading ? <LoadingPlaceholder text="Loading telemetry…" /> : null}
        {latest.isError ? (
          <ApiErrorSurface
            title="Could not load telemetry"
            error={latest.error}
            onRetry={() => void latest.refetch()}
          />
        ) : null}
        {online && sample ? (
          <div className={styles.sections}>
            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Risk</h3>
              <DeviceMetaRow
                label="Tier"
                value={sample.risk_tier ? <Tag name={sample.risk_tier ?? 'low'} /> : '—'}
              />
              <DeviceMetaRow label="Score" value={number(sample.risk_score)} />
              <DeviceMetaRow label="Received" value={formatDateTime(sample.received_at)} />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>CPU & memory</h3>
              <DeviceMetaRow
                label="CPU"
                value={sample.cpu_available === false ? 'Blocked' : percent(sample.cpu_percent)}
              />
              <DeviceMetaRow label="Memory" value={percent(sample.memory_percent)} />
              <DeviceMetaRow label="App heap" value={percent(sample.app_heap_percent)} />
              <DeviceMetaRow label="Cached" value={bytes(sample.memory_cached_bytes)} />
              <DeviceMetaRow label="Buffers" value={bytes(sample.memory_buffers_bytes)} />
              <DeviceMetaRow label="Slab" value={bytes(sample.memory_slab_bytes)} />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Battery</h3>
              <DeviceMetaRow label="Level" value={percent(sample.battery_level)} />
              <DeviceMetaRow label="Temperature" value={temperature(sample.battery_temp_c)} />
              <DeviceMetaRow label="Plugged" value={sample.battery_plugged || '—'} />
              <DeviceMetaRow label="Technology" value={sample.battery_technology || '—'} />
              <DeviceMetaRow
                label="Charge counter"
                value={
                  sample.battery_charge_counter_uah !== undefined
                    ? `${sample.battery_charge_counter_uah} µAh`
                    : '—'
                }
              />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Thermal & storage</h3>
              <DeviceMetaRow
                label="Thermal status"
                value={thermalStatusLabel(sample.thermal_status)}
              />
              <DeviceMetaRow
                label="Headroom"
                value={sample.thermal_headroom !== undefined ? sample.thermal_headroom.toFixed(2) : '—'}
              />
              <DeviceMetaRow
                label="Data free"
                value={freePercent(sample.storage_data_free_bytes, sample.storage_data_total_bytes)}
              />
              <DeviceMetaRow
                label="Data"
                value={`${bytes(sample.storage_data_free_bytes)} / ${bytes(sample.storage_data_total_bytes)}`}
              />
              <DeviceMetaRow
                label="Emulated"
                value={`${bytes(sample.storage_emulated_free_bytes)} / ${bytes(sample.storage_emulated_total_bytes)}`}
              />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Power & posture</h3>
              <DeviceMetaRow label="Power save" value={booleanLabel(sample.power_save_mode)} />
              <DeviceMetaRow label="Idle" value={booleanLabel(sample.device_idle_mode)} />
              <DeviceMetaRow label="Interactive" value={booleanLabel(sample.interactive)} />
              <DeviceMetaRow label="Low RAM" value={booleanLabel(sample.low_ram_device)} />
              <DeviceMetaRow label="Locked" value={booleanLabel(sample.device_locked)} />
              <DeviceMetaRow label="Rooted" value={booleanLabel(sample.root_detected)} />
              <DeviceMetaRow label="Emulator" value={booleanLabel(sample.emulator)} />
              <DeviceMetaRow
                label="SELinux"
                value={
                  sample.selinux_available === false
                    ? 'Unavailable'
                    : booleanLabel(sample.selinux_enforcing)
                }
              />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Agent health</h3>
              <DeviceMetaRow
                label="GC"
                value={
                  sample.gc_count !== undefined || sample.gc_time_ms !== undefined
                    ? `${number(sample.gc_count)} runs · ${number(sample.gc_time_ms)} ms`
                    : '—'
                }
              />
              <DeviceMetaRow label="PSS" value={bytes(sample.pss_bytes)} />
              <DeviceMetaRow label="RSS" value={bytes(sample.rss_bytes)} />
              <DeviceMetaRow label="Threads" value={number(sample.thread_count)} />
              <DeviceMetaRow label="Read" value={bytes(sample.process_read_bytes)} />
              <DeviceMetaRow label="Written" value={bytes(sample.process_write_bytes)} />
            </div>

            <div className={styles.section}>
              <h3 className={styles.sectionTitle}>Network</h3>
              <DeviceMetaRow
                label="Throughput"
                value={`${bytes(sample.network_rx_bps)}↓ · ${bytes(sample.network_tx_bps)}↑`}
              />
              <DeviceMetaRow
                label="Utilisation"
                value={percent(sample.network_utilization_percent)}
              />
              <DeviceMetaRow label="Metered" value={booleanLabel(sample.network_metered)} />
              <DeviceMetaRow
                label="Wi-Fi RSSI"
                value={sample.wifi_rssi_dbm !== undefined ? `${sample.wifi_rssi_dbm} dBm` : '—'}
              />
              <DeviceMetaRow
                label="Wi-Fi freq"
                value={
                  sample.wifi_frequency_mhz !== undefined
                    ? `${sample.wifi_frequency_mhz} MHz`
                    : '—'
                }
              />
              <DeviceMetaRow
                label="Container"
                value={
                  sample.container_network_available === false
                    ? 'Unavailable'
                    : `${bytes(sample.container_rx_bps)}↓ · ${bytes(sample.container_tx_bps)}↑`
                }
              />
            </div>

            {sample.wifi_identity_available || sample.installed_apps_available ? (
              <div className={styles.section}>
                <h3 className={styles.sectionTitle}>Privacy-gated</h3>
                {sample.wifi_ssid ? <DeviceMetaRow label="SSID" value={sample.wifi_ssid} /> : null}
                {sample.wifi_bssid ? <DeviceMetaRow label="BSSID" value={sample.wifi_bssid} /> : null}
                {sample.ip_addresses ? (
                  <DeviceMetaRow label="IP" value={sample.ip_addresses} />
                ) : null}
                {sample.dns_servers ? (
                  <DeviceMetaRow label="DNS" value={sample.dns_servers} />
                ) : null}
                {sample.installed_apps_available ? (
                  <DeviceMetaRow label="Installed apps" value={number(sample.installed_app_count)} />
                ) : null}
                {sample.uid_network_available ? (
                  <DeviceMetaRow
                    label="UID network"
                    value={`${bytes(sample.uid_network_rx_bytes)}↓ · ${bytes(sample.uid_network_tx_bytes)}↑`}
                  />
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}
        {!online ? (
          <StatusSurface
            icon="wifi-off"
            tone="warning"
            title="Live sample unavailable"
            detail="The latest sample is only shown while the device is connected. History and statistics remain below."
          />
        ) : null}
      </DeviceCard>

      <DeviceCard title="Statistics">
        {stats.isLoading ? <LoadingPlaceholder text="Loading statistics…" /> : null}
        <DeviceMetaRow label="Risk score" value={metric(stats.data?.riskScore)} />
        <DeviceMetaRow label="CPU" value={metric(stats.data?.cpuPercent)} />
        <DeviceMetaRow label="Memory" value={metric(stats.data?.memoryPercent)} />
        <DeviceMetaRow label="App heap" value={metric(stats.data?.appHeapPercent)} />
        <DeviceMetaRow label="Battery" value={metric(stats.data?.batteryLevel)} />
        <DeviceMetaRow label="Network util" value={metric(stats.data?.networkUtilizationPercent)} />
        <DeviceMetaRow label="Thermal headroom" value={metric(stats.data?.thermalHeadroom)} />
        <DeviceMetaRow label="GC time" value={metric(stats.data?.gcTimeMs)} />
        <DeviceMetaRow label="PSS" value={metric(stats.data?.pssBytes)} />
        <DeviceMetaRow label="Threads" value={metric(stats.data?.threadCount)} />
        <DeviceMetaRow label="Samples" value={stats.data?.sampleCount ?? '—'} />
      </DeviceCard>

      <DeviceCard
        title="History"
        actions={
          <div className={styles.toolbar}>
            <Button variant="secondary" size="sm" disabled={entries.length === 0} onClick={() => exportHistory('json')}>
              Export JSON
            </Button>
            <Button variant="secondary" size="sm" disabled={entries.length === 0} onClick={() => exportHistory('csv')}>
              Export CSV
            </Button>
            <DeviceSurfaceAction surface="telemetry" level="delete">
              <Button variant="destructive" size="sm" onClick={() => setClearOpen(true)}>
                Clear history
              </Button>
            </DeviceSurfaceAction>
          </div>
        }
      >
        {history.isLoading ? <LoadingPlaceholder text="Loading telemetry history…" /> : null}
        {entries.length > 0 ? (
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Received</th>
                  <th className={table.headCell}>Risk</th>
                  <th className={table.headCell}>CPU</th>
                  <th className={table.headCell}>Memory</th>
                  <th className={table.headCell}>Battery</th>
                  <th className={table.headCell}>Network</th>
                  <th className={table.headCell}>Storage</th>
                  <th className={table.headCell}>Thermal</th>
                </tr>
              </thead>
              <tbody>
                {entries.map((entry) => (
                  <tr key={entry.id ?? entry.receivedAt}>
                    <td className={table.cell}>{formatDateTime(entry.receivedAt)}</td>
                    <td className={table.cell}>
                      <Tag name={entry.riskTier ?? 'low'} /> {entry.riskScore ?? '—'}
                    </td>
                    <td className={table.cell}>{percent(entry.cpuPercent)}</td>
                    <td className={table.cell}>{percent(entry.memoryPercent)}</td>
                    <td className={table.cell}>{percent(entry.batteryLevel)}</td>
                    <td className={table.cell}>{percent(entry.networkUtilizationPercent)}</td>
                    <td className={table.cell}>
                      {freePercent(entry.storageDataFreeBytes, entry.storageDataTotalBytes)}
                    </td>
                    <td className={table.cell}>{thermalStatusLabel(entry.thermalStatus)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
        {!history.isLoading && entries.length === 0 ? (
          <ArtSurface
            topic="telemetry"
            title="No telemetry samples yet"
            detail="Samples appear here after the device sends its first heartbeat."
          />
        ) : null}
      </DeviceCard>

      <ConfirmModal
        isOpen={clearOpen}
        title="Clear telemetry history?"
        destructive
        body={<p style={{ margin: 0 }}>Every stored telemetry sample for this device will be removed.</p>}
        confirmText="Clear history"
        isConfirming={clear.isPending}
        onConfirm={() => {
          void (async () => {
            try {
              await clear.mutateAsync({ deviceId: imei });
              notifySuccess('Telemetry history cleared', imei);
              setClearOpen(false);
              void latest.refetch();
              void stats.refetch();
              void history.refetch();
            } catch (err) {
              notifyError('Could not clear telemetry history', describeError(err));
            }
          })();
        }}
        onDismiss={() => setClearOpen(false)}
      />
    </div>
  );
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
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
