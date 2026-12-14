import { describe, expect, it } from 'vitest';
import {
  RANGES,
  attentionList,
  attentionReasons,
  batteryTone,
  estateSummary,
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
  thermalTone,
  timelineSegments,
} from '@/ui/pages/telemetry/chart-data';
import type { EstateTelemetryEntry, TelemetryHistoryEntry } from '@/hooks/telemetry';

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

  it('computes storage used from a history sample', () => {
    expect(historyStorageUsedPct({ storageDataFreeBytes: 25, storageDataTotalBytes: 100 })).toBe(75);
    expect(historyStorageUsedPct({})).toBeUndefined();
    expect(historyStorageUsedPct({ storageDataFreeBytes: 1, storageDataTotalBytes: 0 })).toBeUndefined();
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

function device(extra: Partial<EstateTelemetryEntry> = {}): EstateTelemetryEntry {
  return { device_id: 'd', name: 'D', online: true, has_telemetry: true, ...extra };
}

describe('load and battery tones', () => {
  it('warns at 80 and goes critical at 95 for load, with no data staying neutral', () => {
    expect(loadTone(79.9)).toBe('ok');
    expect(loadTone(80)).toBe('warning');
    expect(loadTone(95)).toBe('critical');
    expect(loadTone(undefined)).toBe('neutral');
  });

  it('treats a falling battery as worse', () => {
    expect(batteryTone(50)).toBe('ok');
    expect(batteryTone(20)).toBe('warning');
    expect(batteryTone(10)).toBe('critical');
  });
});

describe('attentionReasons', () => {
  it('is empty for a healthy device', () => {
    const healthy = device({
      risk_tier: 'low',
      cpu_percent: 10,
      memory_percent: 30,
      battery_level: 100,
      thermal_status: 0,
      storage_data_free_bytes: 90,
      storage_data_total_bytes: 100,
    });
    expect(attentionReasons(healthy)).toEqual([]);
  });

  it('does not flag a device just for being offline', () => {
    expect(attentionReasons(device({ online: false, risk_tier: 'low', cpu_percent: 5 }))).toEqual([]);
  });

  it('lists each breached threshold with its tone', () => {
    const reasons = attentionReasons(
      device({
        risk_tier: 'critical',
        cpu_percent: 96,
        memory_percent: 85,
        thermal_status: 4,
        storage_data_free_bytes: 5,
        storage_data_total_bytes: 100,
      }),
    );
    expect(Object.fromEntries(reasons.map((r) => [r.key, r.tone]))).toEqual({
      risk: 'critical',
      cpu: 'critical',
      memory: 'warning',
      thermal: 'critical',
      storage: 'critical',
    });
    expect(reasons.find((r) => r.key === 'cpu')?.label).toBe('CPU 96%');
  });

  it('caps battery at warning because the payload has no charging flag', () => {
    const [reason] = attentionReasons(device({ battery_level: 4 }));
    expect(reason).toMatchObject({ key: 'battery', tone: 'warning', label: 'Battery 4%' });
  });

  it('ignores CPU when the platform blocks it', () => {
    expect(attentionReasons(device({ cpu_available: false, cpu_percent: 99 }))).toEqual([]);
  });
});

describe('attentionList and estateSummary', () => {
  const fleet = [
    device({ device_id: 'ok', name: 'Fine', risk_score: 5, risk_tier: 'low', cpu_percent: 5 }),
    device({ device_id: 'warn', name: 'Warm', risk_score: 50, risk_tier: 'medium' }),
    device({ device_id: 'crit', name: 'Hot', risk_score: 90, risk_tier: 'critical' }),
    device({ device_id: 'crit2', name: 'Hotter', risk_score: 95, risk_tier: 'critical' }),
    device({ device_id: 'silent', name: 'Silent', has_telemetry: false, risk_score: 99, risk_tier: 'critical' }),
  ];

  it('ranks critical before warning, then by risk score, and skips silent devices', () => {
    expect(attentionList(fleet).map((item) => item.device.device_id)).toEqual(['crit2', 'crit', 'warn']);
  });

  it('summarises counts and the highest-risk reporting device', () => {
    const summary = estateSummary(fleet);
    expect(summary).toMatchObject({ total: 5, reporting: 4, online: 5 });
    expect(summary.attention).toHaveLength(3);
    expect(summary.highestRisk?.device_id).toBe('crit2');
  });

  it('has no highest-risk device when nothing reports a score', () => {
    expect(estateSummary([device({ risk_score: undefined })]).highestRisk).toBeUndefined();
  });
});

