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
  batteryTone,
  deviceLabel,
  fleetSummary,
  histogram,
  historyStorageUsedPct,
  loadTone,
  makeTimeFormatter,
  numericSeries,
  pickFocusDevice,
  rangeById,
  riskTone,
  seriesPoints,
  sortHistory,
  storageUsedPct,
  thermalLabel,
  thermalTempTone,
  thermalTone,
  timelineSegments,
  type AttentionItem,
  type FleetSummary,
  type RangeId,
  type RangeOption,
} from './chart-data';

const BAND_WARNING: ChartTone = 'warning';
const BAND_CRITICAL: ChartTone = 'critical';
const HEATMAP_LIMIT = 12;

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

  const summary = useMemo(() => fleetSummary(devices), [devices]);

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
  const storage = kpiSeries(
    entries,
    (entry) => historyStorageUsedPct(entry),
    focusDevice ? storageUsedPct(focusDevice) : undefined,
  );

  const reportableCount = reporting.filter((device) => device.device_id).length;

  const heatRows = useMemo(
    () =>
      [...reporting]
        .filter((device) => device.device_id)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, HEATMAP_LIMIT)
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
      title="Telemetry"
      subTitle="Fleet health and per-device trends"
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
        <section className={styles.section} aria-labelledby="telemetry-fleet">
          <h2 id="telemetry-fleet" className={styles.sectionTitle}>
            Fleet
          </h2>
          <FleetStrip summary={summary} />

          <div className={styles.grid}>
            <div className={styles.narrow}>
              <ChartPanel
                heading="Needs attention"
                hint="Devices past a warning or critical threshold, worst first. Select one to inspect it below."
              >
                <AttentionPanel
                  items={summary.attention}
                  reporting={summary.reporting}
                  selectedId={resolvedFocus}
                  onSelect={setFocusId}
                />
              </ChartPanel>
            </div>

            <div className={styles.wide}>
              <ChartPanel
                heading="Fleet snapshot"
                hint="Latest sample per device. In every column darker means worse; Drain is battery used."
              >
                <div className={styles.heatScroll}>
                  <Heatmap
                    className={styles.heatInner}
                    columns={heatColumns}
                    rows={heatRows}
                    formatValue={heatFormat}
                    aria-label="Fleet snapshot heatmap"
                  />
                </div>
                {heatRows.length < reportableCount && (
                  <p className={styles.heatNote}>
                    Showing the {heatRows.length} highest-risk of {reportableCount} reporting devices.
                  </p>
                )}
              </ChartPanel>
            </div>
          </div>
        </section>

        <section className={styles.section} aria-labelledby="telemetry-device">
          <div className={styles.sectionHead}>
            <h2 id="telemetry-device" className={styles.sectionTitle}>
              Device detail
            </h2>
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
          </div>

          <div className={styles.kpis}>
            <KpiTile
              label="CPU"
              value={formatMetric(cpu.value, '')}
              unit="%"
              delta={cpu.delta}
              deltaSuffix="%"
              tone={loadTone(cpu.value)}
              trend={cpu.trend}
              hint={focusDevice ? `${deviceLabel(focusDevice)} · last ${range.label}` : `Last ${range.label}`}
            />
            <KpiTile
              label="Memory"
              value={formatMetric(memory.value, '')}
              unit="%"
              delta={memory.delta}
              deltaSuffix="%"
              tone={loadTone(memory.value)}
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
              hint="Falling is worse"
            />
            <KpiTile
              label="Storage"
              value={formatMetric(storage.value, '')}
              unit="%"
              delta={storage.delta}
              deltaSuffix="%"
              tone={loadTone(storage.value)}
              trend={storage.trend}
              hint="Data partition used"
            />
          </div>

          <div className={styles.grid}>
            <div className={styles.wide}>
              <ChartPanel
                heading="Load with thresholds"
                hint="CPU and memory share one axis. Shaded bands mark warning (80–95%) and critical (95%+)."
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
              <ChartPanel heading="Thermal" hint="Temperature on its own axis. Bands mark warm and hot.">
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

            <div className={styles.full}>
              <ChartPanel
                heading="State timeline"
                hint="When each risk tier and thermal state held. Hover a segment for its window."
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
          </div>
        </section>

        <section className={styles.section} aria-labelledby="telemetry-spread">
          <h2 id="telemetry-spread" className={styles.sectionTitle}>
            Across the fleet
          </h2>
          <div className={styles.grid}>
            <div className={styles.narrow}>
              <ChartPanel heading="CPU distribution" hint="How many devices sit in each CPU band right now.">
                <Histogram buckets={cpuHistogram} valueLabel="devices" aria-label="CPU distribution" />
              </ChartPanel>
            </div>

            <div className={styles.wide}>
              <ChartPanel
                heading="Risk trend by device"
                hint="Risk score over the selected range for the highest-risk devices."
              >
                <div className={styles.sparkGrid}>
                  {sparkDevices.map((device) => (
                    <FleetSparkCell
                      key={device.device_id}
                      device={device}
                      range={range}
                      refreshKey={refreshKey}
                    />
                  ))}
                </div>
              </ChartPanel>
            </div>
          </div>
        </section>
      </div>
    </Page>
  );
}

function FleetStrip({ summary }: { summary: FleetSummary }) {
  const styles = useStyles2(getStyles);
  const critical = summary.attention.filter((item) => item.tone === 'critical').length;
  const warning = summary.attention.length - critical;
  const attentionTone: ChartTone = critical > 0 ? 'critical' : warning > 0 ? 'warning' : 'ok';
  const reportingTone: ChartTone =
    summary.reporting === summary.total ? 'ok' : summary.reporting === 0 ? 'critical' : 'warning';
  const onlineTone: ChartTone =
    summary.online === summary.total ? 'ok' : summary.online === 0 ? 'critical' : 'warning';
  const top = summary.highestRisk;

  return (
    <div className={styles.kpis}>
      <KpiTile
        label="Reporting"
        value={String(summary.reporting)}
        unit={`/ ${summary.total}`}
        tone={reportingTone}
        hint="Devices sending telemetry"
      />
      <KpiTile
        label="Online"
        value={String(summary.online)}
        unit={`/ ${summary.total}`}
        tone={onlineTone}
        hint="Connected right now"
      />
      <KpiTile
        label="Need attention"
        value={String(summary.attention.length)}
        tone={attentionTone}
        hint={summary.attention.length === 0 ? 'All within thresholds' : `${critical} critical · ${warning} warning`}
      />
      <KpiTile
        label="Highest risk"
        value={top?.risk_score === undefined ? '—' : String(Math.round(top.risk_score))}
        tone={riskTone(top?.risk_tier)}
        hint={top ? `${deviceLabel(top)} · ${top.risk_tier ?? 'unscored'}` : 'No risk scores yet'}
      />
    </div>
  );
}

const ATTENTION_PREVIEW = 6;

function AttentionPanel({
  items,
  reporting,
  selectedId,
  onSelect,
}: {
  items: AttentionItem[];
  reporting: number;
  selectedId?: string;
  onSelect: (deviceId: string) => void;
}) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const [expanded, setExpanded] = useState(false);

  if (items.length === 0) {
    return (
      <p className={styles.allClear} style={{ color: toneColor(theme, reporting === 0 ? 'neutral' : 'ok') }}>
        {reporting === 0
          ? 'No devices are reporting telemetry yet.'
          : `All ${reporting} reporting ${reporting === 1 ? 'device is' : 'devices are'} within thresholds.`}
      </p>
    );
  }

  const visible = expanded ? items : items.slice(0, ATTENTION_PREVIEW);

  return (
    <div className={styles.attention}>
      <ul className={styles.attentionList}>
        {visible.map((item) => {
          const id = item.device.device_id;
          const color = toneColor(theme, item.tone);

          return (
            <li key={id ?? deviceLabel(item.device)}>
              <button
                type="button"
                className={styles.attentionRow}
                aria-pressed={id !== undefined && id === selectedId}
                disabled={id === undefined}
                onClick={() => id !== undefined && onSelect(id)}
              >
                <span className={styles.attentionHead}>
                  <span className={styles.dot} style={{ background: color }} aria-hidden="true" />
                  <span className={styles.attentionName} title={deviceLabel(item.device)}>
                    {deviceLabel(item.device)}
                  </span>
                </span>
                <span className={styles.chips}>
                  {item.reasons.map((reason) => (
                    <span
                      key={reason.key}
                      className={styles.chip}
                      style={{ color: toneColor(theme, reason.tone), borderColor: toneColor(theme, reason.tone) }}
                    >
                      {reason.label}
                    </span>
                  ))}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
      {items.length > ATTENTION_PREVIEW && (
        <Button variant="secondary" size="sm" onClick={() => setExpanded((open) => !open)}>
          {expanded ? 'Show fewer' : `Show all ${items.length}`}
        </Button>
      )}
    </div>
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

function FleetSparkCell({
  device,
  range,
  refreshKey,
}: {
  device: EstateTelemetryEntry;
  range: RangeOption;
  refreshKey: number;
}) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const [end, setEnd] = useState(() => Date.now());
  useEffect(() => {
    setEnd(Date.now());
  }, [device.device_id, range.id, refreshKey]);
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
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(3) }),
  section: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.5) }),
  sectionHead: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1.5),
    flexWrap: 'wrap',
  }),
  sectionTitle: css({
    margin: 0,
    fontSize: theme.typography.h5.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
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
    gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
    gap: theme.spacing(1.5),
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(12, minmax(0, 1fr))',
    gap: theme.spacing(2),
    alignItems: 'stretch',
    minWidth: 0,
    '@media (max-width: 1100px)': { gridTemplateColumns: '1fr' },
  }),
  wide: css({ gridColumn: 'span 7', minWidth: 0, '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  narrow: css({ gridColumn: 'span 5', minWidth: 0, '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  full: css({ gridColumn: 'span 12', minWidth: 0, '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
  panel: css({ height: '100%' }),
  heatScroll: css({ overflowX: 'auto', overflowY: 'hidden', paddingBottom: 2, minWidth: 0 }),
  heatInner: css({ minWidth: 520 }),
  heatNote: css({
    margin: `${theme.spacing(1)} 0 0`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
  }),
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
  allClear: css({
    margin: 0,
    padding: theme.spacing(3),
    textAlign: 'center',
    fontSize: theme.typography.sm.fontSize,
  }),
  attention: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), alignItems: 'flex-start' }),
  attentionList: css({
    listStyle: 'none',
    margin: 0,
    padding: 0,
    width: '100%',
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.75),
  }),
  attentionRow: css({
    width: '100%',
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: theme.spacing(0.5),
    padding: theme.spacing(1),
    textAlign: 'left',
    cursor: 'pointer',
    color: theme.colors.text.primary,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    '&:hover': { borderColor: theme.colors.border.medium },
    '&[aria-pressed="true"]': { borderColor: theme.colors.primary.border },
    '&:disabled': { cursor: 'default' },
  }),
  attentionHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 0, maxWidth: '100%' }),
  dot: css({ width: 8, height: 8, borderRadius: '50%', flexShrink: 0 }),
  attentionName: css({
    fontSize: theme.typography.body.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  chips: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5) }),
  chip: css({
    padding: `1px ${theme.spacing(0.75)}`,
    fontSize: theme.typography.sm.fontSize,
    border: '1px solid',
    borderRadius: theme.shape.radius.pill,
    fontVariantNumeric: 'tabular-nums',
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
