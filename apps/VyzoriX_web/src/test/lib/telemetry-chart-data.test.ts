import { describe, expect, it } from 'vitest';
import {
  RANGES,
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
} from '@/ui/pages/telemetry/chart-data';
import type { TelemetryHistoryEntry } from '@/hooks/telemetry';

function entry(receivedAt: number, extra: Partial<TelemetryHistoryEntry> = {}): TelemetryHistoryEntry {
  return { receivedAt, ...extra };
}

describe('rangeById', () => {
  it('returns the requested range and falls back to one hour', () => {
    expect(rangeById('15m').ms).toBe(15 * 60_000);
    expect(rangeById('7d').ms).toBe(7 * 24 * 60 * 60_000);
    expect(RANGES.map((range) => range.id)).toEqual(['15m', '1h', '6h', '24h', '7d']);
  });
});

describe('sortHistory', () => {
  it('orders samples oldest first without mutating the input', () => {
    const input = [entry(3), entry(1), entry(2)];
    expect(sortHistory(input).map((sample) => sample.receivedAt)).toEqual([1, 2, 3]);
    expect(input.map((sample) => sample.receivedAt)).toEqual([3, 1, 2]);
  });
});

describe('seriesPoints and numericSeries', () => {
  const entries = [entry(1, { cpuPercent: 10 }), entry(2, { cpuPercent: undefined }), entry(3, { cpuPercent: 30 })];

  it('drops samples without a value', () => {
    expect(seriesPoints(entries, (sample) => sample.cpuPercent)).toEqual([
      { x: 1, y: 10 },
      { x: 3, y: 30 },
    ]);
    expect(numericSeries(entries, (sample) => sample.cpuPercent)).toEqual([10, 30]);
  });
});

describe('tones', () => {
  it('maps risk tiers to tones', () => {
    expect(riskTone('low')).toBe('ok');
    expect(riskTone('medium')).toBe('warning');
    expect(riskTone('critical')).toBe('critical');
    expect(riskTone(undefined)).toBe('neutral');
  });

  it('maps thermal status to tones and labels', () => {
    expect(thermalTone(0)).toBe('ok');
    expect(thermalTone(2)).toBe('warning');
    expect(thermalTone(5)).toBe('critical');
    expect(thermalTone(undefined)).toBe('neutral');
    expect(thermalLabel(3)).toBe('Severe');
    expect(thermalLabel(undefined)).toBe('Unknown');
  });
});

describe('timelineSegments', () => {
  it('merges consecutive samples with the same state', () => {
    const entries = [
      entry(0, { riskTier: 'low' }),
      entry(10, { riskTier: 'low' }),
      entry(20, { riskTier: 'high' }),
    ];
    const segments = timelineSegments(entries, (sample) => ({
      tone: riskTone(sample.riskTier),
      label: sample.riskTier ?? 'unknown',
    }));

    expect(segments).toHaveLength(2);
    expect(segments[0]).toMatchObject({ start: 0, end: 20, tone: 'ok' });
    expect(segments[1]).toMatchObject({ start: 20, end: 30_020, tone: 'critical' });
  });
});

describe('histogram', () => {
  it('buckets values into ten-point bands and marks the hot ones', () => {
    const buckets = histogram([0, 5, 42, 85, 97, 100]);
    expect(buckets).toHaveLength(10);
    expect(buckets[0]?.value).toBe(2);
    expect(buckets[4]?.value).toBe(1);
    expect(buckets[8]?.value).toBe(1);
    expect(buckets[9]?.value).toBe(2);
    expect(buckets[8]?.tone).toBe('warning');
    expect(buckets[9]?.tone).toBe('critical');
  });
});

describe('estate helpers', () => {
  it('computes storage used from free and total bytes', () => {
    expect(storageUsedPct({ storage_data_free_bytes: 25, storage_data_total_bytes: 100 })).toBe(75);
    expect(storageUsedPct({})).toBeUndefined();
    expect(storageUsedPct({ storage_data_free_bytes: 1, storage_data_total_bytes: 0 })).toBeUndefined();
  });

  it('picks the highest-risk device as the focus', () => {
    expect(
      pickFocusDevice([
        { device_id: 'a', risk_score: 10 },
        { device_id: 'b', risk_score: 90 },
        { device_id: 'c', risk_score: 40 },
      ]),
    ).toBe('b');
    expect(pickFocusDevice([])).toBeUndefined();
  });
});

describe('makeTimeFormatter', () => {
  it('omits the date inside a day and includes it beyond', () => {
    const stamp = Date.UTC(2026, 11, 13, 14, 5);
    expect(makeTimeFormatter(rangeById('1h'))(stamp)).toMatch(/14:05/);
    expect(makeTimeFormatter(rangeById('7d'))(stamp)).toMatch(/Dec/);
  });
});
