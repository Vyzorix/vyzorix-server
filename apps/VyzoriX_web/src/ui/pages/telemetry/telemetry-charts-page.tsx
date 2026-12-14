import { css } from '@emotion/css';
import {
  Button,
  Card,
  EmptyState,
  Heatmap,
  Histogram,
  KpiTile,
  LoadingPlaceholder,
  RadioButtonGroup,
  Select,
  Sparkline,
  StateTimeline,
  TimeSeriesChart,
  toneColor,
  useStyles2,
  type ChartTone,
  type HeatmapColumn,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useEffect, useMemo, useState } from 'react';
import type { EstateTelemetryEntry, TelemetryHistoryEntry } from '@/hooks/telemetry';
import { useEstateTelemetry, useTelemetryHistory } from '@/hooks/telemetry/use-telemetry';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { Page } from '@/ui/components/layout';
import {
  RANGES,
  deviceLabel,
  histogram,
  makeTimeFormatter,
  numericSeries,
  pickFocusDevice,
  rangeById,
  riskTone,
  seriesPoints,
  sortHistory,
  storageUsedPct,
  thermalLabel,
  thermalTone,
  timelineSegments,
  type RangeId,
  type RangeOption,
} from './chart-data';

const BAND_WARNING: ChartTone = 'warning';
const BAND_CRITICAL: ChartTone = 'critical';

function cpuTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value >= 95) return 'critical';
  if (value >= 80) return 'warning';

  return 'ok';
}

function batteryTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value <= 10) return 'critical';
  if (value <= 20) return 'warning';

  return 'ok';
}

function thermalTempTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value >= 60) return 'critical';
  if (value >= 45) return 'warning';

  return 'ok';
}

function formatMetric(value: number | undefined, suffix: string): string {
  return value === undefined ? '—' : `${Math.round(value)}${suffix}`;
}

function kpiSeries(
  entries: TelemetryHistoryEntry[],
  pick: (entry: TelemetryHistoryEntry) => number | undefined,
  fallback: number | undefined,
) {
  const values = numericSeries(entries, pick);
  const value = values.at(-1) ?? fallback;
  const delta = values.length > 1 ? (values.at(-1) ?? 0) - (values[0] ?? 0) : undefined;

  return { value, delta, trend: values };
}

export function TelemetryChartsPage() {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const estate = useEstateTelemetry();
  const devices = useMemo(() => estate.data?.devices ?? [], [estate.data?.devices]);
  const reporting = useMemo(() => devices.filter((device) => device.has_telemetry !== false), [devices]);

  const [focusId, setFocusId] = useState<string>();
  const [rangeId, setRangeId] = useState<RangeId>('1h');
  const [refreshKey, setRefreshKey] = useState(0);

  const range = rangeById(rangeId);
  const resolvedFocus = focusId ?? pickFocusDevice(reporting);
  const focusDevice = reporting.find((device) => device.device_id === resolvedFocus);
  const [windowEnd, setWindowEnd] = useState(() => Date.now());
  useEffect(() => {
    setWindowEnd(Date.now());
  }, [rangeId, resolvedFocus, refreshKey]);
  const windowStart = windowEnd - range.ms;

  const history = useTelemetryHistory(resolvedFocus, {
    start: windowStart,
    end: windowEnd,
    limit: 500,
  });
  const entries = useMemo(() => sortHistory(history.data?.entries ?? []), [history.data?.entries]);
  const formatTime = useMemo(() => makeTimeFormatter(range), [range]);

  const cpu = kpiSeries(entries, (entry) => entry.cpuPercent, focusDevice?.cpu_percent);
  const memory = kpiSeries(entries, (entry) => entry.memoryPercent, focusDevice?.memory_percent);
  const thermal = kpiSeries(entries, (entry) => entry.thermalTemp, undefined);
  const battery = kpiSeries(entries, (entry) => entry.batteryLevel, focusDevice?.battery_level);

  const heatRows = useMemo(
    () =>
      [...reporting]
        .filter((device) => device.device_id)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, 12)
        .map((device) => ({
          key: device.device_id ?? deviceLabel(device),
          label: deviceLabel(device),
          values: {
            cpu: device.cpu_available === false ? undefined : device.cpu_percent,
            memory: device.memory_percent,
            thermal: device.thermal_status,
            battery: device.battery_level === undefined ? undefined : 100 - device.battery_level,
            storage: storageUsedPct(device),
            risk: device.risk_score,
          },
        })),
    [reporting],
  );

  const cpuHistogram = useMemo(
    () =>
      histogram(
        reporting
          .filter((device) => device.cpu_available !== false)
          .map((device) => device.cpu_percent)
          .filter((value): value is number => value !== undefined),
      ),
    [reporting],
  );

  const sparkDevices = useMemo(
    () =>
      [...reporting]
        .filter((device) => device.device_id)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, 6),
    [reporting],
  );

  const heatColumns: HeatmapColumn[] = [
    { key: 'cpu', label: 'CPU', max: 100 },
    { key: 'memory', label: 'Memory', max: 100 },
    { key: 'thermal', label: 'Thermal', max: 6 },
    { key: 'battery', label: 'Drain', max: 100 },
    { key: 'storage', label: 'Storage', max: 100 },
    { key: 'risk', label: 'Risk', max: 100 },
  ];

  const heatFormat = (value: number, column: HeatmapColumn) => {
    if (column.key === 'thermal') return thermalLabel(Math.round(value));
    if (column.key === 'risk') return String(Math.round(value));

    return `${Math.round(value)}%`;
  };

  const enoughSamples = entries.length > 1;

  if (estate.isLoading) return <LoadingPlaceholder text="Loading telemetry…" />;

  if (estate.isError) {
    return (
      <ApiErrorSurface
        title="Could not load telemetry"
        error={estate.error}
        onRetry={() => void estate.refetch()}
      />
    );
  }

  if (devices.length === 0) {
    return <EmptyState message="No devices in this estate yet." icon="activity" />;
  }

  return (
    <Page
      title="Telemetry charts"
      subTitle="Six reusable patterns, wired to live telemetry"
      actions={
        <Button
          variant="secondary"
          size="sm"
          icon="refresh-cw"
          onClick={() => {
            setRefreshKey((key) => key + 1);
            void estate.refetch();
          }}
        >
          Refresh
        </Button>
      }
    >
      <div className={styles.stack}>
        <div className={styles.toolbar}>
          <label className={styles.control}>
            <span className={styles.controlLabel}>Device</span>
            <Select
              value={resolvedFocus ?? ''}
              onChange={(event) => setFocusId(event.target.value)}
              aria-label="Focus device"
            >
              {reporting
                .filter((device) => device.device_id)
                .map((device) => (
                  <option key={device.device_id} value={device.device_id}>
                    {deviceLabel(device)}
                  </option>
                ))}
            </Select>
          </label>
          <RadioButtonGroup
            options={RANGES.map((option) => ({ label: option.label, value: option.id }))}
            value={rangeId}
            onChange={(next) => setRangeId(next)}
            aria-label="Time range"
          />
          <span className={styles.window}>
            {entries.length} samples · {history.isFetching ? 'refreshing…' : 'live'}
          </span>
        </div>

        <div className={styles.kpis}>
          <KpiTile
            label="CPU"
            value={formatMetric(cpu.value, '')}
            unit="%"
            delta={cpu.delta}
            deltaSuffix="%"
            tone={cpuTone(cpu.value)}
            trend={cpu.trend}
            hint={focusDevice ? `${deviceLabel(focusDevice)} · last ${range.label}` : `Last ${range.label}`}
          />
          <KpiTile
            label="Memory"
            value={formatMetric(memory.value, '')}
            unit="%"
            delta={memory.delta}
            deltaSuffix="%"
            tone={cpuTone(memory.value)}
            trend={memory.trend}
            hint="Resident set as a share of total"
          />
          <KpiTile
            label="Thermal"
            value={formatMetric(thermal.value, '')}
            unit="°C"
            delta={thermal.delta}
            deltaSuffix="°C"
            tone={thermalTempTone(thermal.value)}
            trend={thermal.trend}
            hint="45 °C warns, 60 °C throttles"
          />
          <KpiTile
            label="Battery"
            value={formatMetric(battery.value, '')}
            unit="%"
            delta={battery.delta}
            deltaSuffix="%"
            tone={batteryTone(battery.value)}
            trend={battery.trend}
            hint="Direction is inverted: falling is worse"
          />
        </div>

        <div className={styles.grid}>
          <div className={styles.wide}>
            <ChartPanel
              heading="Load with thresholds"
              hint="Two series on one axis; the shaded bands are warning and critical, so the chart reads without colour."
            >
              {enoughSamples ? (
                <TimeSeriesChart
                  series={[
                    {
                      key: 'cpu',
                      label: 'CPU',
                      unit: '%',
                      color: toneColor(theme, 'ok'),
                      points: seriesPoints(entries, (entry) => entry.cpuPercent),
                    },
                    {
                      key: 'memory',
                      label: 'Memory',
                      unit: '%',
                      color: toneColor(theme, 'neutral'),
                      points: seriesPoints(entries, (entry) => entry.memoryPercent),
                    },
                  ]}
                  bands={[
                    { from: 80, to: 95, tone: BAND_WARNING, label: 'Warning 80–95%' },
                    { from: 95, to: 100, tone: BAND_CRITICAL, label: 'Critical 95%+' },
                  ]}
                  yDomain={[0, 100]}
                  formatValue={(value, unit) => `${Math.round(value)}${unit ?? ''}`}
                  formatTime={formatTime}
                  aria-label="CPU and memory with thresholds"
                />
              ) : (
                <NoSamples />
              )}
            </ChartPanel>
          </div>

          <div className={styles.narrow}>
            <ChartPanel
              heading="Thermal"
              hint="Temperature alone, with the throttling bands. Use one chart per unit — never a dual axis."
            >
              {enoughSamples ? (
                <TimeSeriesChart
                  series={[
                    {
                      key: 'thermal',
                      label: 'Thermal',
                      unit: '°C',
                      color: toneColor(theme, 'critical'),
                      points: seriesPoints(entries, (entry) => entry.thermalTemp),
                    },
                  ]}
                  bands={[
                    { from: 45, to: 60, tone: BAND_WARNING, label: 'Warm 45–60 °C' },
                    { from: 60, to: 90, tone: BAND_CRITICAL, label: 'Hot 60 °C+' },
                  ]}
                  formatValue={(value, unit) => `${Math.round(value)}${unit ?? ''}`}
                  formatTime={formatTime}
                  aria-label="Thermal temperature with thresholds"
                />
              ) : (
                <NoSamples />
              )}
            </ChartPanel>
          </div>

          <div className={styles.wide}>
            <ChartPanel
              heading="State timeline"
              hint="State, not magnitude: when each risk tier and thermal state held. Hover a segment for its window."
            >
              <StateTimeline
                rows={[
                  {
                    label: 'Risk tier',
                    segments: timelineSegments(entries, (entry) => ({
                      tone: riskTone(entry.riskTier),
                      label: entry.riskTier ?? 'unknown',
                    })),
                  },
                  {
                    label: 'Thermal',
                    segments: timelineSegments(entries, (entry) => ({
                      tone: thermalTone(entry.thermalStatus),
                      label: thermalLabel(entry.thermalStatus),
                    })),
                  },
                ]}
                formatTime={formatTime}
                aria-label="Risk tier and thermal state over time"
              />
            </ChartPanel>
          </div>

          <div className={styles.narrow}>
            <ChartPanel
              heading="Fleet snapshot"
              hint="Latest sample per device, normalised per column. Darker is worse; every column is oriented so higher means worse."
            >
              <Heatmap
                columns={heatColumns}
                rows={heatRows}
                formatValue={heatFormat}
                aria-label="Fleet snapshot heatmap"
              />
            </ChartPanel>
          </div>

          <div className={styles.narrow}>
            <ChartPanel
              heading="CPU distribution"
              hint="How many devices sit in each CPU band right now. Histograms answer fleet questions, not device questions."
            >
              <Histogram buckets={cpuHistogram} valueLabel="devices" aria-label="CPU distribution" />
            </ChartPanel>
          </div>

          <div className={styles.wide}>
            <ChartPanel
              heading="Device sparklines"
              hint="Risk score over the selected range for the highest-risk devices. One row per device, no shared axis."
            >
              <div className={styles.sparkGrid}>
                {sparkDevices.map((device) => (
                  <FleetSparkCell key={device.device_id} device={device} range={range} />
                ))}
              </div>
            </ChartPanel>
          </div>
        </div>
      </div>
    </Page>
  );
}

function ChartPanel({
  heading,
  hint,
  children,
}: {
  heading: string;
  hint: string;
  children: React.ReactNode;
}) {
  const styles = useStyles2(getStyles);

  return (
    <Card heading={heading} className={styles.panel}>
      <p className={styles.hint}>{hint}</p>
      {children}
    </Card>
  );
}

function NoSamples() {
  const styles = useStyles2(getStyles);

  return <p className={styles.empty}>Not enough samples in this window. Widen the range.</p>;
}

function FleetSparkCell({ device, range }: { device: EstateTelemetryEntry; range: RangeOption }) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const [end, setEnd] = useState(() => Date.now());
  useEffect(() => {
    setEnd(Date.now());
  }, [device.device_id, range.id]);
  const history = useTelemetryHistory(device.device_id, {
    start: end - range.ms,
    end,
    limit: 80,
  });
  const entries = sortHistory(history.data?.entries ?? []);
  const values = numericSeries(entries, (entry) => entry.riskScore);
  const last = values.at(-1) ?? device.risk_score;
  const tone = riskTone(device.risk_tier);

  return (
    <div className={styles.sparkCell}>
      <div className={styles.sparkHead}>
        <span className={styles.sparkName} title={deviceLabel(device)}>
          {deviceLabel(device)}
        </span>
        <span className={styles.sparkValue} style={{ color: toneColor(theme, tone) }}>
          {last === undefined ? '—' : Math.round(last)}
        </span>
      </div>
      {values.length > 1 ? (
        <Sparkline values={values} color={toneColor(theme, tone)} height={36} />
      ) : (
        <span className={styles.sparkEmpty}>No history in range</span>
      )}
      <span className={styles.sparkMeta}>
        {thermalLabel(device.thermal_status)} ·{' '}
        {device.cpu_available === false
          ? 'CPU blocked'
          : device.cpu_percent === undefined
            ? 'no CPU sample'
            : `${Math.round(device.cpu_percent)}% CPU`}
      </span>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  toolbar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    flexWrap: 'wrap',
  }),
  control: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(1) }),
  controlLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  window: css({
    marginLeft: 'auto',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    fontVariantNumeric: 'tabular-nums',
  }),
  kpis: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(12, minmax(0, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'start',
    '@media (max-width: 1100px)': { gridTemplateColumns: '1fr' },
  }),
  wide: css({ gridColumn: 'span 7', '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  narrow: css({ gridColumn: 'span 5', '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  panel: css({ height: '100%' }),
  hint: css({
    margin: `0 0 ${theme.spacing(1.5)}`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    lineHeight: 1.5,
  }),
  empty: css({
    margin: 0,
    padding: theme.spacing(3),
    textAlign: 'center',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  sparkGrid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
    gap: theme.spacing(1.5),
    '@media (max-width: 720px)': { gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' },
  }),
  sparkCell: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    minWidth: 0,
  }),
  sparkHead: css({ display: 'flex', alignItems: 'baseline', gap: theme.spacing(0.5) }),
  sparkName: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.primary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  sparkValue: css({
    marginLeft: 'auto',
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    fontVariantNumeric: 'tabular-nums',
  }),
  sparkEmpty: css({
    padding: `${theme.spacing(1)} 0`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
  }),
  sparkMeta: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
});
