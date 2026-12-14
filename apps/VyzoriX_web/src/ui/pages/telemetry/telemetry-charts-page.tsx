import { css } from '@emotion/css';
import {
  Button,
  Card,
  EmptyState,
  Heatmap,
  Histogram,
  KpiTile,
  LoadingPlaceholder,
  Combobox,
  RadioButtonGroup,
  Sparkline,
  StateTimeline,
  TimeSeriesBars,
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
  bucketBars,
  deviceLabel,
  estateSummary,
  histogram,
  historyLoadPct,
  historyStorageUsedPct,
  loadTone,
  makeTimeFormatter,
  numericSeries,
  pickFocusDevice,
  rangeById,
  riskScoreTone,
  riskTone,
  sortHistory,
  storageUsedPct,
  thermalLabel,
  thermalTempTone,
  thermalTone,
  timelineSegments,
  toneStatusLabel,
  type AttentionItem,
  type EstateSummary,
  type RangeId,
  type RangeOption,
} from './chart-data';

const HEATMAP_LIMIT = 20;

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

  const summary = useMemo(() => estateSummary(devices), [devices]);

  const [focusId, setFocusId] = useState<string>();
  const [rangeId, setRangeId] = useState<RangeId>('1h');
  const [refreshKey, setRefreshKey] = useState(0);

  const range = rangeById(rangeId);
  const resolvedFocus = focusId ?? pickFocusDevice(devices);
  const focusDevice = devices.find((device) => device.device_id === resolvedFocus);
  const focusOnline = focusDevice?.online === true;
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

  // Normal Android blocks CPU stats, so the compute slot falls back to the app
  // heap, which is always reported.
  const estateUsesCpu = devices.some(
    (device) => device.cpu_available !== false && device.cpu_percent !== undefined,
  );
  const focusUsesCpu = focusDevice
    ? focusDevice.cpu_available !== false &&
      (focusDevice.cpu_percent !== undefined ||
        entries.some((entry) => entry.cpuPercent !== undefined))
    : estateUsesCpu;
  const focusUsesLoad =
    !focusUsesCpu &&
    focusDevice?.load_available !== false &&
    entries.some((entry) => historyLoadPct(entry) !== undefined);
  const computeLabel = focusUsesCpu ? 'CPU' : focusUsesLoad ? 'Load' : 'App heap';
  const estateComputeLabel = estateUsesCpu ? 'CPU' : 'App heap';
  const computePick = (entry: TelemetryHistoryEntry) =>
    focusUsesCpu ? entry.cpuPercent : focusUsesLoad ? historyLoadPct(entry) : entry.appHeapPercent;

  // Only treat the latest estate sample as current when the device is online;
  // an offline device shows history if it exists, otherwise "—".
  const compute = kpiSeries(
    entries,
    computePick,
    focusOnline
      ? focusUsesCpu
        ? focusDevice?.cpu_percent
        : focusUsesLoad
          ? undefined
          : focusDevice?.app_heap_percent
      : undefined,
  );
  const memory = kpiSeries(
    entries,
    (entry) => entry.memoryPercent,
    focusOnline ? focusDevice?.memory_percent : undefined,
  );
  const thermal = kpiSeries(entries, (entry) => entry.thermalTemp, undefined);
  const battery = kpiSeries(
    entries,
    (entry) => entry.batteryLevel,
    focusOnline ? focusDevice?.battery_level : undefined,
  );
  const storage = kpiSeries(
    entries,
    (entry) => historyStorageUsedPct(entry),
    focusOnline && focusDevice ? storageUsedPct(focusDevice) : undefined,
  );

  const estateCount = devices.filter((device) => device.device_id).length;

  const heatRows = useMemo(
    () =>
      [...devices]
        .filter((device) => device.device_id)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, HEATMAP_LIMIT)
        .map((device) => ({
          key: device.device_id ?? deviceLabel(device),
          label: deviceLabel(device),
          values:
            device.has_telemetry === false
              ? {}
              : {
                  compute: estateUsesCpu
                    ? device.cpu_available === false
                      ? undefined
                      : device.cpu_percent
                    : device.app_heap_percent,
                  memory: device.memory_percent,
                  thermal: device.thermal_status,
                  battery: device.battery_level,
                  storage: storageUsedPct(device),
                  risk: device.risk_score,
                },
        })),
    [devices, estateUsesCpu],
  );

  const computeHistogram = useMemo(
    () =>
      histogram(
        reporting
          .map((device) =>
            estateUsesCpu
              ? device.cpu_available === false
                ? undefined
                : device.cpu_percent
              : device.app_heap_percent,
          )
          .filter((value): value is number => value !== undefined),
      ),
    [reporting, estateUsesCpu],
  );

  const sparkDevices = useMemo(
    () =>
      [...devices]
        .filter((device) => device.device_id)
        .sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0))
        .slice(0, 6),
    [devices],
  );

  const heatColumns: HeatmapColumn[] = [
    { key: 'compute', label: estateComputeLabel, max: 100 },
    { key: 'memory', label: 'Memory', max: 100 },
    { key: 'thermal', label: 'Thermal', max: 6 },
    { key: 'battery', label: 'Battery', max: 100 },
    { key: 'storage', label: 'Storage', max: 100 },
    { key: 'risk', label: 'Risk', max: 100 },
  ];

  const heatFormat = (value: number, column: HeatmapColumn) => {
    if (column.key === 'thermal') return thermalLabel(Math.round(value));
    if (column.key === 'risk') return String(Math.round(value));

    return `${Math.round(value)}%`;
  };

  const heatToneFor = (value: number, column: HeatmapColumn): ChartTone => {
    if (column.key === 'thermal') return thermalTone(value);
    if (column.key === 'battery') return batteryTone(value);
    if (column.key === 'risk') return riskScoreTone(value);

    return loadTone(value);
  };

  const computeBars = useMemo(
    () => bucketBars(entries, computePick, loadTone),
    [entries, focusUsesCpu, focusUsesLoad],
  );
  const memoryBars = useMemo(
    () => bucketBars(entries, (entry) => entry.memoryPercent, loadTone),
    [entries],
  );
  const thermalBars = useMemo(
    () => bucketBars(entries, (entry) => entry.thermalTemp, thermalTempTone),
    [entries],
  );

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
      subTitle="Estate health and per-device trends"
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
        <section className={styles.section} aria-labelledby="telemetry-estate">
          <h2 id="telemetry-estate" className={styles.sectionTitle}>
            Estate
          </h2>
          <EstateStrip summary={summary} />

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
              <ChartPanel heading="Estate snapshot" hint="Latest sample per device.">
                <div className={styles.heatScroll}>
                  <Heatmap
                    className={styles.heatInner}
                    columns={heatColumns}
                    rows={heatRows}
                    formatValue={heatFormat}
                    toneFor={heatToneFor}
                    aria-label="Estate snapshot heatmap"
                  />
                </div>
                {heatRows.length < estateCount && (
                  <p className={styles.heatNote}>
                    Showing {heatRows.length} of {estateCount} estate devices.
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
              <div className={styles.control}>
                <span className={styles.controlLabel}>Device</span>
                <Combobox
                  options={devices
                    .filter((device) => device.device_id)
                    .map((device) => ({
                      value: device.device_id as string,
                      label: deviceLabel(device),
                      description: [
                        device.model,
                        device.has_telemetry === false
                          ? 'No telemetry'
                          : device.online
                            ? 'Online'
                            : 'Offline',
                      ]
                        .filter(Boolean)
                        .join(' · '),
                    }))}
                  value={resolvedFocus ?? null}
                  onChange={(next) => {
                    if (next) setFocusId(next);
                  }}
                  searchable
                  placeholder="Select a device"
                  aria-label="Focus device"
                />
              </div>
              {focusDevice ? (
                <span
                  className={styles.deviceStatus}
                  style={{
                    color: toneColor(theme, focusOnline ? 'ok' : 'neutral'),
                    borderColor: toneColor(theme, focusOnline ? 'ok' : 'neutral'),
                  }}
                >
                  {focusOnline ? 'Online' : 'Offline'}
                </span>
              ) : null}
              <RadioButtonGroup
                options={RANGES.map((option) => ({ label: option.label, value: option.id }))}
                value={rangeId}
                onChange={(next) => setRangeId(next)}
                aria-label="Time range"
              />
              <span className={styles.window}>
                {entries.length} samples ·{' '}
                {history.isFetching ? 'refreshing…' : focusOnline ? 'live' : 'offline'}
              </span>
            </div>
          </div>

          <div className={styles.kpis}>
            <KpiTile
              label={computeLabel}
              value={formatMetric(compute.value, '')}
              unit="%"
              delta={compute.delta}
              deltaSuffix="%"
              tone={loadTone(compute.value)}
              trend={compute.trend}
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
            <div className={styles.third}>
              <ChartPanel heading={computeLabel}>
                {enoughSamples ? (
                  <TimeSeriesBars
                    points={computeBars}
                    yDomain={[0, 100]}
                    unit="%"
                    formatValue={(value, unit) => `${Math.round(value)}${unit ?? ''}`}
                    formatTime={formatTime}
                    aria-label={`${computeLabel} over time`}
                  />
                ) : (
                  <NoSamples />
                )}
              </ChartPanel>
            </div>

            <div className={styles.third}>
              <ChartPanel heading="Memory">
                {enoughSamples ? (
                  <TimeSeriesBars
                    points={memoryBars}
                    yDomain={[0, 100]}
                    unit="%"
                    formatValue={(value, unit) => `${Math.round(value)}${unit ?? ''}`}
                    formatTime={formatTime}
                    aria-label="Memory over time"
                  />
                ) : (
                  <NoSamples />
                )}
              </ChartPanel>
            </div>

            <div className={styles.third}>
              <ChartPanel heading="Thermal">
                {enoughSamples ? (
                  <TimeSeriesBars
                    points={thermalBars}
                    unit="°C"
                    formatValue={(value, unit) => `${Math.round(value)}${unit ?? ''}`}
                    formatTime={formatTime}
                    aria-label="Thermal over time"
                  />
                ) : (
                  <NoSamples />
                )}
              </ChartPanel>
            </div>

            <div className={styles.full}>
              <ChartPanel heading="State timeline" hint="Risk tier and thermal state over the window.">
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
            Across the estate
          </h2>
          <div className={styles.grid}>
            <div className={styles.narrow}>
              <ChartPanel
                heading={`${estateComputeLabel} distribution`}
                hint={`How many devices sit in each ${estateComputeLabel} band right now.`}
              >
                <Histogram
                  buckets={computeHistogram}
                  valueLabel="devices"
                  aria-label={`${estateComputeLabel} distribution`}
                />
              </ChartPanel>
            </div>

            <div className={styles.wide}>
              <ChartPanel
                heading="Risk trend by device"
                hint="Risk score over the selected range for the highest-risk devices."
              >
                <div className={styles.sparkGrid}>
                  {sparkDevices.map((device) => (
                    <EstateSparkCell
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

function EstateStrip({ summary }: { summary: EstateSummary }) {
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
                  <span className={styles.attentionName} title={deviceLabel(item.device)}>
                    {deviceLabel(item.device)}
                  </span>
                  <span className={styles.toneBadge} style={{ color, borderColor: color }}>
                    {toneStatusLabel(item.tone)}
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
  hint?: string;
  children: React.ReactNode;
}) {
  const styles = useStyles2(getStyles);

  return (
    <Card heading={heading} className={styles.panel}>
      {hint ? <p className={styles.hint}>{hint}</p> : null}
      {children}
    </Card>
  );
}

function NoSamples() {
  const styles = useStyles2(getStyles);

  return <p className={styles.empty}>Not enough samples in this window. Widen the range.</p>;
}

function EstateSparkCell({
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
  const computeUsesCpu = device.cpu_available !== false;
  const computeValue = computeUsesCpu ? device.cpu_percent : device.app_heap_percent;
  const computeLabel = computeUsesCpu ? 'CPU' : 'heap';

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
        {computeValue === undefined
          ? `no ${computeLabel} sample`
          : `${Math.round(computeValue)}% ${computeLabel}`}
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
  deviceStatus: css({
    padding: '2px 8px',
    borderRadius: 999,
    border: '1px solid',
    fontSize: 11,
    fontWeight: 600,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
    whiteSpace: 'nowrap',
  }),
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
  third: css({ gridColumn: 'span 4', minWidth: 0, '@media (max-width: 1100px)': { gridColumn: 'span 1' } }),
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
  toneBadge: css({
    marginLeft: 'auto',
    padding: '1px 7px',
    borderRadius: 999,
    border: '1px solid',
    fontSize: 11,
    fontWeight: 600,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
    whiteSpace: 'nowrap',
    flexShrink: 0,
  }),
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
