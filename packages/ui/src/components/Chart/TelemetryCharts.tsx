import { css, cx } from '@emotion/css';
import tinycolor from 'tinycolor2';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  ReferenceArea,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { Icon } from '../Icon';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { axisTick, gridColor, tooltipStyles } from './chartTokens';

export type ChartTone = 'ok' | 'warning' | 'critical' | 'neutral';

export interface ChartPoint {
  x: number;
  y?: number;
}

export interface ChartSeries {
  key: string;
  label: string;
  color: string;
  unit?: string;
  points: ChartPoint[];
}

export interface ChartBand {
  from: number;
  to: number;
  tone: ChartTone;
  label?: string;
}

export function toneColor(theme: VyzorixTheme, tone: ChartTone): string {
  switch (tone) {
    case 'ok':
      return theme.colors.success.text;
    case 'warning':
      return theme.colors.warning.text;
    case 'critical':
      return theme.colors.error.text;
    default:
      return theme.colors.text.disabled;
  }
}

function defaultFormatValue(value: number, unit?: string): string {
  const rounded = Math.abs(value) >= 100 ? Math.round(value) : Math.round(value * 10) / 10;

  return `${rounded}${unit ?? ''}`;
}

function defaultFormatTime(x: number): string {
  return new Date(x).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export interface TimeSeriesChartProps {
  series: ChartSeries[];
  bands?: ChartBand[];
  height?: number;
  yDomain?: [number, number | 'auto'];
  formatValue?: (value: number, unit?: string) => string;
  formatTime?: (x: number) => string;
  className?: string;
  'aria-label'?: string;
}

/**
 * TimeSeriesChart is the workhorse: several series on one time axis with shaded
 * threshold bands. Bands carry the "is this bad?" answer even in greyscale, and
 * the tooltip lists every series at once so one hover reads the whole sample.
 */
export function TimeSeriesChart({
  series,
  bands,
  height = 220,
  yDomain,
  formatValue = defaultFormatValue,
  formatTime = defaultFormatTime,
  className,
  'aria-label': ariaLabel,
}: TimeSeriesChartProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);

  const xs = Array.from(new Set(series.flatMap((s) => s.points.map((p) => p.x)))).sort((a, b) => a - b);
  const lookups = series.map((s) => new Map(s.points.map((p) => [p.x, p.y])));
  const rows = xs.map((x) => {
    const row: Record<string, number | undefined> = { x };
    series.forEach((s, index) => {
      row[s.key] = lookups[index]?.get(x);
    });

    return row;
  });

  return (
    <div className={cx(styles.stack, className)}>
      <div className={styles.legend}>
        {series.map((s) => (
          <span key={s.key} className={styles.legendItem}>
            <i className={styles.swatch} style={{ background: s.color }} />
            <span>{s.label}</span>
            {s.unit ? <span className={styles.legendUnit}>{s.unit}</span> : null}
          </span>
        ))}
        {(bands ?? []).map((band) => (
          <span key={`${band.tone}-${band.from}-${band.to}`} className={styles.legendItem}>
            <i
              className={styles.swatch}
              style={{ background: toneColor(theme, band.tone), opacity: 0.35 }}
            />
            <span>{band.label ?? `${band.from}–${band.to}`}</span>
          </span>
        ))}
      </div>

      <div
        className={styles.chart}
        style={{ height }}
        role="img"
        aria-label={ariaLabel ?? 'Time series'}
      >
        <ResponsiveContainer width="100%" height="100%">
          <ComposedChart data={rows} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke={gridColor(theme)} strokeDasharray="2 4" />
            <XAxis
              dataKey="x"
              tickFormatter={(value) => formatTime(Number(value))}
              tick={axisTick(theme)}
              axisLine={{ stroke: gridColor(theme) }}
              tickLine={false}
              minTickGap={28}
              tickMargin={6}
            />
            <YAxis
              width={46}
              domain={yDomain}
              tickFormatter={(value) => formatValue(Number(value))}
              tick={axisTick(theme)}
              axisLine={false}
              tickLine={false}
            />
            <Tooltip
              cursor={{ stroke: theme.colors.text.secondary, strokeDasharray: '3 3', strokeWidth: 1 }}
              content={({ active, payload, label }) => {
                if (!active || !payload?.length) return null;

                return (
                  <div className={styles.tooltip}>
                    <div className={styles.tooltipTitle}>{formatTime(Number(label))}</div>
                    {payload.map((entry) => {
                      const key = String(entry.dataKey ?? '');
                      const meta = series.find((s) => s.key === key);

                      return (
                        <div key={key} className={styles.tooltipRow}>
                          <span className={styles.swatch} style={{ background: String(entry.color) }} />
                          <span className={styles.tooltipKey}>{meta?.label ?? key}</span>
                          <span className={styles.tooltipValue}>
                            {entry.value === undefined || entry.value === null
                              ? '—'
                              : formatValue(Number(entry.value), meta?.unit)}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                );
              }}
            />
            {(bands ?? []).map((band) => (
              <ReferenceArea
                key={`${band.tone}-${band.from}-${band.to}`}
                y1={band.from}
                y2={band.to}
                fill={toneColor(theme, band.tone)}
                fillOpacity={0.1}
                stroke="none"
              />
            ))}
            {series.map((s) => (
              <Line
                key={s.key}
                type="monotone"
                dataKey={s.key}
                name={s.label}
                stroke={s.color}
                strokeWidth={1.8}
                dot={false}
                connectNulls
                isAnimationActive={false}
              />
            ))}
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

export interface SparklineProps {
  values: number[];
  color?: string;
  height?: number;
  filled?: boolean;
  className?: string;
  'aria-label'?: string;
}

export function Sparkline({
  values,
  color,
  height = 32,
  filled = true,
  className,
  'aria-label': ariaLabel,
}: SparklineProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const stroke = color ?? theme.colors.primary.text;
  const gradientId = `spark-${stroke.replace(/[^a-zA-Z0-9]/g, '')}-${values.length}`;
  const data = values.map((value, index) => ({ index, value }));

  return (
    <div
      className={cx(styles.spark, className)}
      style={{ height }}
      role="img"
      aria-label={ariaLabel ?? 'Sparkline'}
    >
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 2, right: 0, bottom: 0, left: 0 }}>
          {filled ? (
            <defs>
              <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={stroke} stopOpacity={0.32} />
                <stop offset="100%" stopColor={stroke} stopOpacity={0} />
              </linearGradient>
            </defs>
          ) : null}
          <Area
            type="monotone"
            dataKey="value"
            stroke={stroke}
            strokeWidth={1.4}
            fill={filled ? `url(#${gradientId})` : 'none'}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export interface HistogramBucket {
  label: string;
  value: number;
  tone?: ChartTone;
}

export interface HistogramProps {
  buckets: HistogramBucket[];
  height?: number;
  valueLabel?: string;
  className?: string;
  'aria-label'?: string;
}

/** Histogram answers "how many devices are in this range?" at a glance. */
export function Histogram({
  buckets,
  height = 180,
  valueLabel = 'devices',
  className,
  'aria-label': ariaLabel,
}: HistogramProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const palette = theme.colors.primary.text;

  return (
    <div
      className={cx(styles.chart, className)}
      style={{ height }}
      role="img"
      aria-label={ariaLabel ?? 'Distribution'}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={buckets} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke={gridColor(theme)} strokeDasharray="2 4" />
          <XAxis
            dataKey="label"
            tick={axisTick(theme)}
            axisLine={{ stroke: gridColor(theme) }}
            tickLine={false}
            tickMargin={6}
            interval="preserveStartEnd"
          />
          <YAxis
            width={34}
            allowDecimals={false}
            tick={axisTick(theme)}
            axisLine={false}
            tickLine={false}
          />
          <Tooltip
            cursor={{ fill: theme.colors.action.hover, opacity: 0.4 }}
            content={({ active, payload, label }) => {
              if (!active || !payload?.length) return null;
              const bucket = payload[0]?.payload as HistogramBucket | undefined;

              return (
                <div className={styles.tooltip}>
                  <div className={styles.tooltipTitle}>{label}</div>
                  <div className={styles.tooltipRow}>
                    <span className={styles.tooltipKey}>{valueLabel}</span>
                    <span className={styles.tooltipValue}>{bucket?.value ?? 0}</span>
                  </div>
                </div>
              );
            }}
          />
          <Bar dataKey="value" radius={[2, 2, 0, 0]} isAnimationActive={false}>
            {buckets.map((bucket) => (
              <Cell
                key={bucket.label}
                fill={bucket.tone ? toneColor(theme, bucket.tone) : palette}
              />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

export interface BarSeriesPoint {
  x: number;
  y?: number;
  tone?: ChartTone;
}

export interface TimeSeriesBarsProps {
  points: BarSeriesPoint[];
  height?: number;
  yDomain?: [number, number | 'auto'];
  unit?: string;
  formatValue?: (value: number, unit?: string) => string;
  formatTime?: (x: number) => string;
  className?: string;
  'aria-label'?: string;
}

/**
 * TimeSeriesBars renders one bar per sample, coloured by severity, so the chart
 * reads like the distribution histogram: red is bad, with no bands or legend copy.
 */
export function TimeSeriesBars({
  points,
  height = 200,
  yDomain,
  unit,
  formatValue = defaultFormatValue,
  formatTime = defaultFormatTime,
  className,
  'aria-label': ariaLabel,
}: TimeSeriesBarsProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const data = points.filter((point) => point.y !== undefined);
  if (data.length === 0) return <p className={styles.empty}>No samples in this window.</p>;

  return (
    <div
      className={cx(styles.chart, className)}
      style={{ height }}
      role="img"
      aria-label={ariaLabel ?? 'Time series'}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke={gridColor(theme)} strokeDasharray="2 4" />
          <XAxis
            dataKey="x"
            tickFormatter={(value) => formatTime(Number(value))}
            tick={axisTick(theme)}
            axisLine={{ stroke: gridColor(theme) }}
            tickLine={false}
            minTickGap={28}
            tickMargin={6}
          />
          <YAxis
            width={42}
            domain={yDomain}
            tickFormatter={(value) => formatValue(Number(value))}
            tick={axisTick(theme)}
            axisLine={false}
            tickLine={false}
          />
          <Tooltip
            cursor={{ fill: theme.colors.action.hover, opacity: 0.35 }}
            content={({ active, payload, label }) => {
              if (!active || !payload?.length) return null;
              const point = payload[0]?.payload as BarSeriesPoint | undefined;

              return (
                <div className={styles.tooltip}>
                  <div className={styles.tooltipTitle}>{formatTime(Number(label))}</div>
                  <div className={styles.tooltipRow}>
                    <span className={styles.tooltipKey}>
                      {point?.tone ? toneStatusLabel(point.tone) : ''}
                    </span>
                    <span className={styles.tooltipValue}>
                      {point?.y === undefined ? '—' : formatValue(Number(point.y), unit)}
                    </span>
                  </div>
                </div>
              );
            }}
          />
          <Bar dataKey="y" radius={[2, 2, 0, 0]} isAnimationActive={false}>
            {data.map((point, index) => (
              <Cell
                key={`${point.x}-${index}`}
                fill={point.tone ? toneColor(theme, point.tone) : theme.colors.primary.text}
              />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

export interface TimelineSegment {
  start: number;
  end: number;
  tone: ChartTone;
  label?: string;
}

export interface TimelineRow {
  label: string;
  segments: TimelineSegment[];
}

export interface StateTimelineProps {
  rows: TimelineRow[];
  formatTime?: (x: number) => string;
  className?: string;
  'aria-label'?: string;
}

/**
 * StateTimeline shows how a state changed over time rather than its magnitude.
 * It is the clearest chart for risk tier and thermal status.
 */
export function StateTimeline({
  rows,
  formatTime = defaultFormatTime,
  className,
  'aria-label': ariaLabel,
}: StateTimelineProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const all = rows.flatMap((row) => row.segments);
  const tones = Array.from(new Set(all.map((segment) => segment.tone)));

  if (all.length === 0) {
    return <p className={styles.empty}>No samples in this window.</p>;
  }

  const min = Math.min(...all.map((segment) => segment.start));
  const max = Math.max(...all.map((segment) => segment.end));
  const span = Math.max(1, max - min);

  return (
    <div className={cx(styles.timeline, className)}>
      <div role="img" aria-label={ariaLabel ?? 'State timeline'}>
        {rows.map((row) => (
          <div key={row.label} className={styles.timelineRow}>
            <span className={styles.timelineLabel}>{row.label}</span>
            <div className={styles.timelineTrack}>
              {row.segments.map((segment) => {
                const left = ((segment.start - min) / span) * 100;
                const width = Math.max(0.6, ((segment.end - segment.start) / span) * 100);
                const title = `${row.label}: ${segment.label ?? segment.tone} · ${formatTime(segment.start)}–${formatTime(segment.end)}`;

                return (
                  <span
                    key={`${segment.start}-${segment.tone}`}
                    className={styles.timelineSegment}
                    title={title}
                    style={{
                      left: `${left}%`,
                      width: `${width}%`,
                      background: toneColor(theme, segment.tone),
                    }}
                  />
                );
              })}
            </div>
          </div>
        ))}
      </div>
      <div className={styles.timelineAxis}>
        <span>{formatTime(min)}</span>
        <span>{formatTime(max)}</span>
      </div>
      <div className={styles.legend}>
        {tones.map((tone) => (
          <span key={tone} className={styles.legendItem}>
            <i className={styles.swatch} style={{ background: toneColor(theme, tone) }} />
            <span>{tone}</span>
          </span>
        ))}
      </div>
    </div>
  );
}

export interface HeatmapColumn {
  key: string;
  label: string;
  max?: number;
}

export interface HeatmapRow {
  key: string;
  label: string;
  values: Record<string, number | undefined>;
}

export interface HeatmapProps {
  columns: HeatmapColumn[];
  rows: HeatmapRow[];
  formatValue?: (value: number, column: HeatmapColumn) => string;
  toneFor?: (value: number, column: HeatmapColumn) => ChartTone | undefined;
  hint?: string;
  className?: string;
  'aria-label'?: string;
}

function heatFill(theme: VyzorixTheme, ratio: number): string {
  const clamped = Math.max(0, Math.min(1, ratio));
  const success = tinycolor(theme.colors.success.text);
  const warning = tinycolor(theme.colors.warning.text);
  const critical = tinycolor(theme.colors.error.text);
  const base =
    clamped <= 0.5
      ? tinycolor.mix(success, warning, clamped * 200)
      : tinycolor.mix(warning, critical, (clamped - 0.5) * 200);

  return tinycolor.mix(base, theme.colors.background.primary, 58).toHexString();
}

/** Discrete severity tint: the cell colour itself says ok / warning / critical. */
function heatToneFill(theme: VyzorixTheme, tone: ChartTone): string {
  return tinycolor.mix(theme.colors.background.primary, toneColor(theme, tone), 26).toHexString();
}

/** Heatmap compares one metric across many rows without drawing 12 line charts. */
export function Heatmap({
  columns,
  rows,
  formatValue = (value) => String(Math.round(value)),
  toneFor,
  hint,
  className,
  'aria-label': ariaLabel,
}: HeatmapProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const maxima = new Map(
    columns.map((column) => {
      const observed = Math.max(
        0,
        ...rows.map((row) => row.values[column.key] ?? 0).filter((value) => Number.isFinite(value)),
      );

      return [column.key, Math.max(1, column.max ?? observed)];
    }),
  );

  return (
    <div className={cx(styles.heatmap, className)} role="img" aria-label={ariaLabel ?? 'Heatmap'}>
      <div
        className={styles.heatGrid}
        style={{ gridTemplateColumns: `minmax(110px, 1.6fr) repeat(${columns.length}, minmax(0, 1fr))` }}
      >
        <span />
        {columns.map((column) => (
          <span key={column.key} className={styles.heatColumn}>
            {column.label}
          </span>
        ))}
        {rows.map((row) => (
          <FragmentRow
            key={row.key}
            row={row}
            columns={columns}
            maxima={maxima}
            formatValue={formatValue}
            toneFor={toneFor}
            theme={theme}
          />
        ))}
      </div>
      {hint ? <p className={styles.heatHint}>{hint}</p> : null}
    </div>
  );
}

function FragmentRow({
  row,
  columns,
  maxima,
  formatValue,
  toneFor,
  theme,
}: {
  row: HeatmapRow;
  columns: HeatmapColumn[];
  maxima: Map<string, number>;
  formatValue: (value: number, column: HeatmapColumn) => string;
  toneFor?: (value: number, column: HeatmapColumn) => ChartTone | undefined;
  theme: VyzorixTheme;
}) {
  const styles = useStyles2(getStyles);

  return (
    <>
      <span className={styles.heatRowLabel} title={row.label}>
        {row.label}
      </span>
      {columns.map((column) => {
        const value = row.values[column.key];
        const max = maxima.get(column.key) ?? 1;

        if (value === undefined) {
          return (
            <span key={column.key} className={styles.heatCell} style={{ color: theme.colors.text.disabled }}>
              —
            </span>
          );
        }

        const tone = toneFor?.(value, column);
        const fill = tone ? heatToneFill(theme, tone) : heatFill(theme, value / max);
        const color = tone ? toneColor(theme, tone) : theme.colors.getContrastText(fill);

        return (
          <span
            key={column.key}
            className={styles.heatCell}
            title={`${row.label} · ${column.label}: ${formatValue(value, column)}`}
            style={{ background: fill, color }}
          >
            {formatValue(value, column)}
          </span>
        );
      })}
    </>
  );
}

export interface KpiTileProps {
  label: string;
  value: string;
  unit?: string;
  delta?: number;
  deltaSuffix?: string;
  tone?: ChartTone;
  trend?: number[];
  hint?: string;
  statusLabel?: string;
  className?: string;
}

function toneStatusLabel(tone: ChartTone): string {
  switch (tone) {
    case 'ok':
      return 'OK';
    case 'warning':
      return 'Warning';
    case 'critical':
      return 'Critical';
    default:
      return 'No data';
  }
}

/** KpiTile pairs the number with its direction and shape, so one glance is enough. */
export function KpiTile({
  label,
  value,
  unit,
  delta,
  deltaSuffix,
  tone = 'neutral',
  trend,
  hint,
  statusLabel,
  className,
}: KpiTileProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const color = toneColor(theme, tone);
  const deltaUp = (delta ?? 0) >= 0;

  return (
    <div className={cx(styles.kpi, className)}>
      <div className={styles.kpiHead}>
        <span className={styles.kpiLabel}>{label}</span>
        <span className={styles.kpiStatus} style={{ color, borderColor: color }}>
          {statusLabel ?? toneStatusLabel(tone)}
        </span>
      </div>
      <div className={styles.kpiValue}>
        {value}
        {unit ? <span className={styles.kpiUnit}>{unit}</span> : null}
      </div>
      {delta !== undefined ? (
        <div className={styles.kpiDelta} style={{ color }}>
          <Icon name={deltaUp ? 'arrow-up' : 'arrow-down'} size="xs" />
          {Math.abs(delta).toFixed(1)}
          {deltaSuffix}
        </div>
      ) : null}
      {trend && trend.length > 1 ? <Sparkline values={trend} color={color} height={30} /> : null}
      {hint ? <span className={styles.kpiHint}>{hint}</span> : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), minWidth: 0 }),
  chart: css({ width: '100%', minWidth: 0 }),
  spark: css({ width: '100%', minWidth: 0 }),
  legend: css({
    display: 'flex',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: theme.spacing(1.5),
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  legendItem: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  legendUnit: css({ color: theme.colors.text.disabled }),
  swatch: css({ width: 8, height: 8, borderRadius: 2, flexShrink: 0 }),
  tooltip: css({
    ...tooltipStyles(theme),
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
  }),
  tooltipTitle: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    marginBottom: theme.spacing(0.25),
  }),
  tooltipRow: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    fontSize: theme.typography.sm.fontSize,
  }),
  tooltipKey: css({ color: theme.colors.text.secondary }),
  tooltipValue: css({
    marginLeft: 'auto',
    fontWeight: theme.typography.fontWeightMedium,
    fontVariantNumeric: 'tabular-nums',
    color: theme.colors.text.primary,
  }),
  empty: css({
    margin: 0,
    padding: theme.spacing(2),
    textAlign: 'center',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
  }),
  timeline: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  timelineRow: css({
    display: 'grid',
    gridTemplateColumns: '110px minmax(0, 1fr)',
    alignItems: 'center',
    gap: theme.spacing(1),
  }),
  timelineLabel: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  timelineTrack: css({
    position: 'relative',
    height: 18,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    overflow: 'hidden',
  }),
  timelineSegment: css({
    position: 'absolute',
    top: 0,
    bottom: 0,
    minWidth: 2,
    opacity: 0.9,
  }),
  timelineAxis: css({
    display: 'flex',
    justifyContent: 'space-between',
    paddingLeft: 118,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    fontVariantNumeric: 'tabular-nums',
  }),
  heatmap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1), minWidth: 0 }),
  heatGrid: css({
    display: 'grid',
    gap: 3,
    alignItems: 'center',
    fontSize: theme.typography.sm.fontSize,
  }),
  heatColumn: css({
    textAlign: 'center',
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
  }),
  heatRowLabel: css({
    color: theme.colors.text.secondary,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    paddingRight: theme.spacing(0.5),
  }),
  heatCell: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    height: 24,
    borderRadius: 3,
    background: theme.colors.background.secondary,
    fontVariantNumeric: 'tabular-nums',
    fontSize: theme.typography.sm.fontSize,
  }),
  heatHint: css({
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
  }),
  kpi: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
    minWidth: 0,
  }),
  kpiHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  kpiLabel: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  kpiStatus: css({
    marginLeft: 'auto',
    padding: '1px 7px',
    borderRadius: 999,
    border: '1px solid',
    fontSize: 11,
    fontWeight: 600,
    letterSpacing: '0.04em',
    textTransform: 'uppercase',
    lineHeight: 1.5,
    whiteSpace: 'nowrap',
  }),
  kpiValue: css({
    display: 'flex',
    alignItems: 'baseline',
    gap: 2,
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    fontVariantNumeric: 'tabular-nums',
  }),
  kpiUnit: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  kpiDelta: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 2,
    fontSize: theme.typography.sm.fontSize,
    fontVariantNumeric: 'tabular-nums',
  }),
  kpiHint: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.disabled }),
});
