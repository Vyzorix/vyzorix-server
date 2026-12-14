import type { EstateTelemetryEntry, TelemetryHistoryEntry } from '@/hooks/telemetry';
import type {
  BarSeriesPoint,
  ChartPoint,
  ChartTone,
  HistogramBucket,
  TimelineSegment,
} from '@vyzorix/ui';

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

/** Risk is a 0-100 score; 50 warns, 75 is critical. */
export function riskScoreTone(score?: number): ChartTone {
  if (score === undefined) return 'neutral';
  if (score >= 75) return 'critical';
  if (score >= 50) return 'warning';

  return 'ok';
}

export function toneStatusLabel(tone: ChartTone): string {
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

interface FrameLoad {
  load1?: number;
  load5?: number;
  load15?: number;
  cpuCores?: number;
  loadAvailable?: boolean;
}

function frameLoad(entry: TelemetryHistoryEntry): FrameLoad | undefined {
  if (!entry.payload) return undefined;
  try {
    return JSON.parse(entry.payload) as FrameLoad;
  } catch {
    return undefined;
  }
}

/**
 * 1-minute load as a percentage of the device's cores. Load lives in the raw
 * frame payload (the history DTO does not expose it as a top-level field), so
 * it is read from there and falls back to four cores when the frame omits them.
 */
export function historyLoadPct(entry: TelemetryHistoryEntry): number | undefined {
  const frame = frameLoad(entry);
  if (!frame || frame.loadAvailable === false) return undefined;
  const load = frame.load1;
  if (load === undefined || !Number.isFinite(load)) return undefined;
  const cores = frame.cpuCores && frame.cpuCores > 0 ? frame.cpuCores : 4;

  return Math.min(100, (load / cores) * 100);
}

/**
 * Downsample history into at most `maxBars` tone-coloured bars. Each bar carries
 * its own severity so the chart needs no threshold bands or legend explanation.
 */
export function bucketBars(
  entries: TelemetryHistoryEntry[],
  pick: (entry: TelemetryHistoryEntry) => number | undefined,
  tone: (value: number) => ChartTone,
  maxBars = 24,
): BarSeriesPoint[] {
  const samples: { x: number; y: number }[] = [];
  for (const entry of entries) {
    const y = pick(entry);
    if (entry.receivedAt !== undefined && isNumber(y)) samples.push({ x: entry.receivedAt, y });
  }
  if (samples.length === 0) return [];
  if (samples.length <= maxBars) {
    return samples.map((sample) => ({ x: sample.x, y: sample.y, tone: tone(sample.y) }));
  }

  const buckets: { sum: number; count: number; x: number }[] = [];
  const first = samples[0]!.x;
  const last = samples[samples.length - 1]!.x;
  const width = Math.max(1, (last - first) / maxBars);

  for (const sample of samples) {
    const index = Math.min(maxBars - 1, Math.floor((sample.x - first) / width));
    const bucket = (buckets[index] ??= { sum: 0, count: 0, x: sample.x });
    bucket.sum += sample.y;
    bucket.count += 1;
    bucket.x = sample.x;
  }

  return buckets
    .filter((bucket): bucket is { sum: number; count: number; x: number } => Boolean(bucket))
    .map((bucket) => {
      const average = bucket.sum / bucket.count;

      return { x: bucket.x, y: Math.round(average * 10) / 10, tone: tone(average) };
    });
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

/** Same calculation for a history sample, whose storage fields are camelCase. */
export function historyStorageUsedPct(entry: TelemetryHistoryEntry): number | undefined {
  const free = entry.storageDataFreeBytes;
  const total = entry.storageDataTotalBytes;
  if (free === undefined || total === undefined || total <= 0) return undefined;

  return (1 - free / total) * 100;
}

/** CPU, memory and storage share one band: 80% warns, 95% is critical. */
export function loadTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value >= 95) return 'critical';
  if (value >= 80) return 'warning';

  return 'ok';
}

export function batteryTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value <= 10) return 'critical';
  if (value <= 20) return 'warning';

  return 'ok';
}

export function thermalTempTone(value?: number): ChartTone {
  if (value === undefined) return 'neutral';
  if (value >= 60) return 'critical';
  if (value >= 45) return 'warning';

  return 'ok';
}

const TONE_RANK: Record<ChartTone, number> = { critical: 2, warning: 1, ok: 0, neutral: 0 };

export function worseTone(a: ChartTone, b: ChartTone): ChartTone {
  return TONE_RANK[b] > TONE_RANK[a] ? b : a;
}

export interface AttentionReason {
  key: string;
  label: string;
  tone: ChartTone;
}

export interface AttentionItem {
  device: EstateTelemetryEntry;
  reasons: AttentionReason[];
  tone: ChartTone;
}

/**
 * Why a device needs a look, derived from its latest sample. Offline alone is not
 * a reason: spare devices are meant to be off, and the Online tile already says so.
 * The estate payload has no charging flag, so a low battery caps at warning.
 */
export function attentionReasons(device: EstateTelemetryEntry): AttentionReason[] {
  const reasons: AttentionReason[] = [];
  const push = (key: string, label: string, tone: ChartTone) => {
    if (tone === 'warning' || tone === 'critical') reasons.push({ key, label, tone });
  };

  const riskLevel = riskTone(device.risk_tier);
  push('risk', `Risk ${(device.risk_tier ?? '').toLowerCase()}`, riskLevel);

  if (device.cpu_available !== false && device.cpu_percent !== undefined) {
    push('cpu', `CPU ${Math.round(device.cpu_percent)}%`, loadTone(device.cpu_percent));
  }
  if (device.memory_percent !== undefined) {
    push('memory', `Memory ${Math.round(device.memory_percent)}%`, loadTone(device.memory_percent));
  }
  if (device.thermal_status !== undefined) {
    push('thermal', `Thermal ${thermalLabel(device.thermal_status)}`, thermalTone(device.thermal_status));
  }

  const storage = storageUsedPct(device);
  if (storage !== undefined) push('storage', `Storage ${Math.round(storage)}% full`, loadTone(storage));

  if (device.battery_level !== undefined) {
    const tone = batteryTone(device.battery_level);
    push('battery', `Battery ${Math.round(device.battery_level)}%`, tone === 'critical' ? 'warning' : tone);
  }

  return reasons;
}

/** Reporting devices with at least one reason, worst first, then highest risk score. */
export function attentionList(devices: EstateTelemetryEntry[]): AttentionItem[] {
  const items: AttentionItem[] = [];

  for (const device of devices) {
    if (device.has_telemetry === false) continue;
    const reasons = attentionReasons(device);
    if (reasons.length === 0) continue;
    items.push({ device, reasons, tone: reasons.reduce<ChartTone>((acc, r) => worseTone(acc, r.tone), 'ok') });
  }

  return items.sort(
    (a, b) =>
      TONE_RANK[b.tone] - TONE_RANK[a.tone] ||
      (b.device.risk_score ?? 0) - (a.device.risk_score ?? 0) ||
      deviceLabel(a.device).localeCompare(deviceLabel(b.device)),
  );
}

export interface EstateSummary {
  total: number;
  reporting: number;
  online: number;
  attention: AttentionItem[];
  highestRisk?: EstateTelemetryEntry;
}

export function estateSummary(devices: EstateTelemetryEntry[]): EstateSummary {
  const reporting = devices.filter((device) => device.has_telemetry !== false);
  const scored = reporting.filter((device) => isNumber(device.risk_score));
  const highestRisk = scored.reduce<EstateTelemetryEntry | undefined>(
    (best, device) => (best === undefined || (device.risk_score ?? 0) > (best.risk_score ?? 0) ? device : best),
    undefined,
  );

  return {
    total: devices.length,
    reporting: reporting.length,
    online: devices.filter((device) => device.online).length,
    attention: attentionList(devices),
    highestRisk,
  };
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
