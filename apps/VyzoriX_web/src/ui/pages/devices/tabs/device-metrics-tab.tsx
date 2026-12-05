import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Combobox, ConfirmModal, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { downloadText, toCsv } from '@/lib/download';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { useDeviceMetrics } from '@/hooks/metrics/use-metrics';
import { useClearTelemetry } from '@/hooks/telemetry/use-telemetry';
import { DeviceSurfaceAction } from '@/ui/components/shared/permission-action';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { DeviceCard } from '../device-detail/overview/device-card';
import { DeviceMetaRow } from '../device-detail/overview/device-meta-row';

export interface DeviceMetricsTabProps {
  imei: string;
}

const WINDOW_OPTIONS = [
  { value: '1h', label: 'Last hour' },
  { value: '6h', label: 'Last 6 hours' },
  { value: '24h', label: 'Last 24 hours' },
  { value: '7d', label: 'Last 7 days' },
];

function stat(value: { current?: number; avg?: number; min?: number; max?: number } | undefined) {
  if (!value) return '—';
  const number = (n?: number) => (n === undefined ? '—' : String(n));
  return `${number(value.current)} (avg ${number(value.avg)}, ${number(value.min)}–${number(value.max)})`;
}

export function DeviceMetricsTab({ imei }: DeviceMetricsTabProps) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const [window, setWindow] = useState('6h');
  const metrics = useDeviceMetrics(imei, { window });
  const frames = metrics.data?.frames ?? [];
  const [clearOpen, setClearOpen] = useState(false);
  const clear = useClearTelemetry();

  const exportFrames = (format: 'json' | 'csv') => {
    if (frames.length === 0) return;
    const stamp = new Date().toISOString().slice(0, 10);
    if (format === 'csv') {
      const rows: (string | number | undefined)[][] = [['timestamp', 'risk_score', 'thermal_temp', 'buffer_level']];
      for (const frame of frames) {
        rows.push([frame.timestamp, frame.riskScore, frame.thermalTemp, frame.bufferLevel]);
      }
      downloadText(`metrics-${imei}-${stamp}.csv`, toCsv(rows), 'text/csv');
      return;
    }
    downloadText(`metrics-${imei}-${stamp}.json`, JSON.stringify(frames, null, 2), 'application/json');
  };

  return (
    <div className={styles.stack}>
      <DeviceCard
        title="Metric summary"
        actions={
          <div className={styles.toolbar}>
            <Combobox
              options={WINDOW_OPTIONS}
              value={window}
              onChange={(value) => setWindow(value ?? '6h')}
              aria-label="Time window"
            />
            <Button variant="secondary" size="sm" disabled={frames.length === 0} onClick={() => exportFrames('json')}>
              Export JSON
            </Button>
            <Button variant="secondary" size="sm" disabled={frames.length === 0} onClick={() => exportFrames('csv')}>
              Export CSV
            </Button>
            <DeviceSurfaceAction surface="metrics" level="delete">
              <Button variant="destructive" size="sm" onClick={() => setClearOpen(true)}>
                Clear metrics
              </Button>
            </DeviceSurfaceAction>
          </div>
        }
      >
        {metrics.isLoading ? <LoadingPlaceholder text="Loading metrics…" /> : null}
        {metrics.isError ? (
          <ApiErrorSurface
            title="Could not load device metrics"
            error={metrics.error}
            onRetry={() => void metrics.refetch()}
          />
        ) : null}
        <DeviceMetaRow label="Risk score" value={stat(metrics.data?.stats?.riskScore)} />
        <DeviceMetaRow label="Thermal" value={stat(metrics.data?.stats?.thermalTemp)} />
        <DeviceMetaRow label="Buffer level" value={stat(metrics.data?.stats?.bufferLevel)} />
      </DeviceCard>

      <DeviceCard title="Samples">
        {frames.length > 0 ? (
          <div className={table.wrapper}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th className={table.headCell}>Time</th>
                  <th className={table.headCell}>Risk</th>
                  <th className={table.headCell}>Thermal</th>
                  <th className={table.headCell}>Buffer</th>
                </tr>
              </thead>
              <tbody>
                {frames.map((frame) => (
                  <tr key={frame.timestamp}>
                    <td className={table.cell}>{formatDateTime(frame.timestamp)}</td>
                    <td className={table.cell}>{frame.riskScore ?? '—'}</td>
                    <td className={table.cell}>{frame.thermalTemp !== undefined ? `${frame.thermalTemp}°C` : '—'}</td>
                    <td className={table.cell}>{frame.bufferLevel !== undefined ? `${frame.bufferLevel}%` : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <EmptySurface
            illustration="activity"
            title="No samples in this window"
            detail="Try a wider time window or wait for the next heartbeat."
          />
        )}
      </DeviceCard>

      <ConfirmModal
        isOpen={clearOpen}
        title="Clear metrics?"
        destructive
        body={<p style={{ margin: 0 }}>Metrics are derived from telemetry; clearing them removes the stored samples for this device.</p>}
        confirmText="Clear metrics"
        isConfirming={clear.isPending}
        onConfirm={() => {
          void (async () => {
            try {
              await clear.mutateAsync({ deviceId: imei });
              notifySuccess('Metrics cleared', imei);
              setClearOpen(false);
              void metrics.refetch();
            } catch (err) {
              notifyError('Could not clear metrics', describeError(err));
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
  toolbar: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), flexWrap: 'wrap' }),
  muted: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
});
