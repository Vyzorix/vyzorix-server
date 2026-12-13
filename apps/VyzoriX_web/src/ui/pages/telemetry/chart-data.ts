import type { EstateTelemetryEntry, TelemetryHistoryEntry } from '@/hooks/telemetry';
import type { ChartPoint, ChartTone, HistogramBucket, TimelineSegment } from '@vyzorix/ui';

export type RangeId = '15m' | '1h' | '6h' | '24h' | '7d';

export interface RangeOption {
  id: RangeId;
  label: string;
  ms: number;
}

export const RANGES: RangeOption[] = [
  { id: '15m', label: '15m', ms: 15 * 60_000 },
  { id: '1h', label: '1h', ms: 60 * 60_000 },
  { id: '6h', label: '6h', ms: 6 * 60 * 60_000 },
  { id: '24h', label: '24h', ms: 24 * 60 * 60_000 },
  { id: '7d', label: '7d', ms: 7 * 24 * 60 * 60_000 },
];

export function rangeById(id: RangeId): RangeOption {
  return RANGES.find((range) => range.id === id) ?? RANGES[1]!;
}

const THERMAL_LABELS: Record<number, string> = {
  0: 'None',
  1: 'Light',
  2: 'Moderate',
  3: 'Severe',
  4: 'Critical',
  5: 'Emergency',
  6: 'Shutdown',
};

export function thermalLabel(status?: number): string {
  if (status === undefined) return 'Unknown';

  return THERMAL_LABELS[status] ?? `Status ${status}`;
}

export function riskTone(tier?: string): ChartTone {
  switch ((tier ?? '').toLowerCase()) {
    case 'low':
      return 'ok';
    case 'medium':
      return 'warning';
    case 'high':
    case 'critical':
      return 'critical';
    default:
      return 'neutral';
  }
}

export function thermalTone(status?: number): ChartTone {
  if (status === undefined) return 'neutral';
  if (status <= 1) return 'ok';
  if (status <= 3) return 'warning';

  return 'critical';
}

export function sortHistory(entries: TelemetryHistoryEntry[]): TelemetryHistoryEntry[] {
  return [...entries].sort((a, b) => (a.receivedAt ?? 0) - (b.receivedAt ?? 0));
}

function isNumber(value: number | undefined): value is number {
  return value !== undefined && Number.isFinite(value);
}

export function seriesPoints(
  entries: TelemetryHistoryEntry[],
  pick: (entry: TelemetryHistoryEntry) => number | undefined,
): ChartPoint[] {
  const points: ChartPoint[] = [];
  for (const entry of entries) {
    const y = pick(entry);
    if (entry.receivedAt !== undefined && isNumber(y)) points.push({ x: entry.receivedAt, y });
  }

  return points;
}

export function numericSeries(
  entries: TelemetryHistoryEntry[],
  pick: (entry: TelemetryHistoryEntry) => number | undefined,
): number[] {
  return entries.map(pick).filter(isNumber);
}

export function timelineSegments(
  entries: TelemetryHistoryEntry[],
  pick: (entry: TelemetryHistoryEntry) => { tone: ChartTone; label: string },
  tailMs = 30_000,
): TimelineSegment[] {
  const segments: TimelineSegment[] = [];

  entries.forEach((entry, index) => {
    if (entry.receivedAt === undefined) return;
    const start = entry.receivedAt;
    const next = entries[index + 1]?.receivedAt;
    const end = next !== undefined && next > start ? next : start + tailMs;
    const { tone, label } = pick(entry);
    const previous = segments.at(-1);

    if (previous && previous.tone === tone && previous.label === label && previous.end >= start) {
      previous.end = Math.max(previous.end, end);
      return;
    }

    segments.push({ start, end, tone, label });
  });

  return segments;
}

export function histogram(values: number[], width = 10): HistogramBucket[] {
  const buckets: HistogramBucket[] = [];

  for (let start = 0; start < 100; start += width) {
    const end = Math.min(100, start + width);
    const count = values.filter((value) => value >= start && (end === 100 ? value <= 100 : value < end)).length;
    const tone: ChartTone | undefined = start >= 90 ? 'critical' : start >= 80 ? 'warning' : undefined;
    buckets.push({ label: `${start}–${end}`, value: count, tone });
  }

  return buckets;
}

export function storageUsedPct(entry: EstateTelemetryEntry): number | undefined {
  const free = entry.storage_data_free_bytes;
  const total = entry.storage_data_total_bytes;
  if (free === undefined || total === undefined || total <= 0) return undefined;

  return (1 - free / total) * 100;
}

export function pickFocusDevice(devices: EstateTelemetryEntry[]): string | undefined {
  const withId = devices.filter((device): device is EstateTelemetryEntry & { device_id: string } => Boolean(device.device_id));
  const ranked = [...withId].sort((a, b) => (b.risk_score ?? 0) - (a.risk_score ?? 0));

  return (ranked[0] ?? withId[0])?.device_id;
}

export function deviceLabel(device: EstateTelemetryEntry): string {
  return device.name || device.device_id || 'device';
}

export function makeTimeFormatter(range: RangeOption): (x: number) => string {
  return (x: number) => {
    const date = new Date(x);
    if (range.ms > 24 * 60 * 60_000) {
      return date.toLocaleString([], {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        hour12: false,
      });
    }

    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });
  };
}
