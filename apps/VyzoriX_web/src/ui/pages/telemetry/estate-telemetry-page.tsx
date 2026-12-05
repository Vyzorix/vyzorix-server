import { css } from '@emotion/css';
import {
  Card,
  DonutChart,
  EmptyState,
  LoadingPlaceholder,
  RadialGauge,
  RankedBars,
  useStyles2,
  type BarDatum,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useMemo } from 'react';
import type { EstateTelemetryEntry } from '@/hooks/telemetry';
import { useEstateTelemetry } from '@/hooks/telemetry/use-telemetry';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
import { DeviceTelemetryTab } from '@/ui/pages/devices/tabs/device-telemetry-tab';

export interface EstateTelemetryPageProps {
  imei?: string;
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

const RISK_ORDER = ['low', 'medium', 'high', 'critical', 'unknown'];
const THERMAL_ORDER = ['None', 'Light', 'Moderate', 'Severe', 'Critical', 'Emergency', 'Shutdown', 'Unknown'];
const STORAGE_ORDER = ['<25%', '25–50%', '50–75%', '75–90%', '90%+', 'Unknown'];

function thermalLabel(status?: number): string {
  if (status === undefined) return 'Unknown';
  return THERMAL_STATUS[status] ?? 'Unknown';
}

function storageBucket(device: EstateTelemetryEntry): string {
  const free = device.storage_data_free_bytes;
  const total = device.storage_data_total_bytes;
  if (free === undefined || total === undefined || total <= 0) return 'Unknown';
  const used = (1 - free / total) * 100;
  if (used < 25) return '<25%';
  if (used < 50) return '25–50%';
  if (used < 75) return '50–75%';
  if (used < 90) return '75–90%';
  return '90%+';
}

function average(values: (number | undefined)[]): number | undefined {
  const numbers = values.filter((value): value is number => value !== undefined && Number.isFinite(value));
  if (numbers.length === 0) return undefined;
  return numbers.reduce((sum, value) => sum + value, 0) / numbers.length;
}

function countBy(
  devices: EstateTelemetryEntry[],
  pick: (device: EstateTelemetryEntry) => string,
  order: string[],
): BarDatum[] {
  const counts = new Map<string, number>();
  for (const device of devices) {
    const key = pick(device);
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  return [...counts.entries()]
    .sort(([a], [b]) => {
      const ai = order.indexOf(a);
      const bi = order.indexOf(b);
      return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi);
    })
    .map(([label, value]) => ({ label, value }));
}

function truncate(label: string, max = 20): string {
  return label.length > max ? `${label.slice(0, max - 1)}…` : label;
}

function formatNumber(value: number | undefined, suffix = ''): string {
  return value === undefined ? '—' : `${value.toFixed(1)}${suffix}`;
}

export function EstateTelemetryPage({ imei }: EstateTelemetryPageProps) {
  if (imei) {
    return (
      <Page title="Telemetry" subTitle={`Device ${imei}`}>
        <DeviceTelemetryTab imei={imei} />
      </Page>
    );
  }

  return (
    <Page title="Telemetry" subTitle="Estate health at a glance">
      <EstateTelemetryCharts />
    </Page>
  );
}

function EstateTelemetryCharts() {
  const styles = useStyles2(getStyles);
  const { data, isLoading, isError, error, refetch } = useEstateTelemetry();
  const devices = data?.devices ?? [];

  const summary = useMemo(() => {
    const reporting = devices.filter((device) => device.has_telemetry !== false);
    return {
      reporting,
      online: devices.filter((device) => device.online).length,
      avgRisk: average(reporting.map((device) => device.risk_score)),
      avgCpu: average(
        reporting
          .filter((device) => device.cpu_available !== false)
          .map((device) => device.cpu_percent),
      ),
      avgMemory: average(reporting.map((device) => device.memory_percent)),
      avgBattery: average(reporting.map((device) => device.battery_level)),
      avgStorageUsed: average(
        reporting.map((device) => {
          const free = device.storage_data_free_bytes;
          const total = device.storage_data_total_bytes;
          if (free === undefined || total === undefined || total <= 0) return undefined;
          return (1 - free / total) * 100;
        }),
      ),
    };
  }, [devices]);

  const charts = useMemo(() => {
    const reporting = summary.reporting;
    return {
      risk: countBy(reporting, (device) => device.risk_tier || 'unknown', RISK_ORDER),
      thermal: countBy(reporting, (device) => thermalLabel(device.thermal_status), THERMAL_ORDER),
      storage: countBy(reporting, storageBucket, STORAGE_ORDER),
      deviceClass: countBy(reporting, (device) => device.device_class || 'unknown', []).sort(
        (a, b) => b.value - a.value,
      ),
      topRisk: [...reporting]
        .filter((device) => device.risk_score !== undefined)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, 8)
        .map((device) => ({
          label: truncate(device.name || device.device_id || 'device'),
          value: device.risk_score ?? 0,
        })),
    };
  }, [summary.reporting]);

  if (isLoading) return <LoadingPlaceholder text="Loading estate telemetry…" />;

  if (isError) {
    return (
      <ApiErrorSurface
        title="Could not load estate telemetry"
        error={error}
        onRetry={() => void refetch()}
      />
    );
  }

  if (devices.length === 0) {
    return <EmptyState message="No devices in this estate yet." icon="activity" />;
  }

  return (
    <div className={styles.stack}>
      <div className={styles.stats}>
        <Stat label="Devices" value={String(devices.length)} />
        <Stat label="Reporting" value={String(summary.reporting.length)} />
        <Stat label="Online" value={String(summary.online)} />
        <Stat label="Avg risk" value={formatNumber(summary.avgRisk)} />
      </div>

      <div className={styles.charts}>
        <Card heading="Risk distribution">
          <DonutChart
            data={charts.risk}
            centerLabel={summary.reporting.length === 1 ? 'device' : 'devices'}
            aria-label="Risk distribution"
          />
        </Card>
        <Card heading="Estate load">
          <div className={styles.gauges}>
            <RadialGauge value={summary.avgCpu ?? 0} label="CPU" />
            <RadialGauge value={summary.avgMemory ?? 0} label="Memory" />
            <RadialGauge value={summary.avgBattery ?? 0} label="Battery" />
            <RadialGauge value={summary.avgStorageUsed ?? 0} label="Storage used" />
          </div>
        </Card>
        <Card heading="Device mix">
          <DonutChart
            data={charts.deviceClass}
            centerLabel={summary.reporting.length === 1 ? 'device' : 'devices'}
            aria-label="Device class mix"
          />
        </Card>
        <Card heading="Thermal status">
          <RankedBars data={charts.thermal} aria-label="Thermal status distribution" />
        </Card>
        <Card heading="Storage utilisation">
          <RankedBars data={charts.storage} aria-label="Storage utilisation distribution" />
        </Card>
        <Card heading="Highest risk devices">
          <RankedBars data={charts.topRisk} aria-label="Highest risk devices" />
        </Card>
      </div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.stat}>
      <span className={styles.statValue}>{value}</span>
      <span className={styles.statLabel}>{label}</span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  stats: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(120px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  statValue: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  statLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  charts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
    '@media (max-width: 1100px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
    '@media (max-width: 720px)': { gridTemplateColumns: '1fr' },
  }),
  gauges: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1),
  }),
});
