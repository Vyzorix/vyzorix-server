import { describe, expect, it } from 'vitest';
import { countByLevel, filterLines, levelRank, parseLogcat } from '@/ui/pages/devices/tabs/logcat';

const SAMPLE = [
  '--------- beginning of crash',
  '12-13 00:11:33.958 19703  6585 E AndroidRuntime: FATAL EXCEPTION: vyzorix-telemetry',
  '12-13 00:11:33.959 19703  6585 E AndroidRuntime: kotlinx.serialization.json.internal.JsonEncodingException',
  '12-13 00:12:47.532  8650  8754 W VyzorixTelemetry: telemetry report failed',
  '12-13 00:12:48.001  8650  8754 I VyzorixService: device websocket connected',
  '12-13 00:12:49.100  8650  8754 D OkHttp: --> GET https://api-vyzorix.de5.net/v1/device/x/stream',
  '12-13 00:12:50.200  8650  8754 V VyzorixFirebase: app_open',
].join('\n');

describe('parseLogcat', () => {
  it('splits threadtime lines into time, pid, tid, level, tag and message', () => {
    const lines = parseLogcat(SAMPLE);

    expect(lines).toHaveLength(7);
    expect(lines[1]).toMatchObject({
      time: '12-13 00:11:33.958',
      pid: '19703',
      tid: '6585',
      level: 'E',
      tag: 'AndroidRuntime',
      message: 'FATAL EXCEPTION: vyzorix-telemetry',
    });
  });

  it('keeps a non-entry line as an unlevelled row instead of dropping it', () => {
    const first = parseLogcat(SAMPLE)[0]!;
    expect(first.level).toBe('?');
    expect(first.message).toBe('--------- beginning of crash');
    expect(first.raw).toBe('--------- beginning of crash');
  });

  it('keeps the raw line for copy and download', () => {
    const lines = parseLogcat(SAMPLE);
    expect(lines[2]!.raw).toBe(
      '12-13 00:11:33.959 19703  6585 E AndroidRuntime: kotlinx.serialization.json.internal.JsonEncodingException',
    );
  });

  it('tolerates CRLF and blank lines', () => {
    const lines = parseLogcat('12-13 00:00:00.000  1  2 I Tag: one\r\n\r\n');
    expect(lines).toHaveLength(1);
    expect(lines[0]!.message).toBe('one');
  });

  it('returns nothing for empty input', () => {
    expect(parseLogcat('')).toEqual([]);
  });
});

describe('levelRank', () => {
  it('orders by severity', () => {
    expect(levelRank('V')).toBeLessThan(levelRank('D'));
    expect(levelRank('D')).toBeLessThan(levelRank('I'));
    expect(levelRank('I')).toBeLessThan(levelRank('W'));
    expect(levelRank('W')).toBeLessThan(levelRank('E'));
    expect(levelRank('E')).toBeLessThan(levelRank('F'));
  });
});

describe('countByLevel', () => {
  it('counts each level, including unlevelled rows', () => {
    const counts = countByLevel(parseLogcat(SAMPLE));
    expect(counts.E).toBe(2);
    expect(counts.W).toBe(1);
    expect(counts.I).toBe(1);
    expect(counts.D).toBe(1);
    expect(counts.V).toBe(1);
    expect(counts['?']).toBe(1);
  });
});

describe('filterLines', () => {
  const lines = parseLogcat(SAMPLE);

  it('keeps only the minimum level and above', () => {
    const filtered = filterLines(lines, { minLevel: 'W', tag: '', search: '' });
    expect(filtered.map((line) => line.level)).toEqual(['E', 'E', 'W']);
  });

  it('filters by tag', () => {
    const filtered = filterLines(lines, { minLevel: 'V', tag: 'VyzorixService', search: '' });
    expect(filtered).toHaveLength(1);
    expect(filtered[0]!.message).toBe('device websocket connected');
  });

  it('searches tag and message case-insensitively', () => {
    const filtered = filterLines(lines, { minLevel: 'V', tag: '', search: 'websocket' });
    expect(filtered).toHaveLength(1);
    expect(filtered[0]!.tag).toBe('VyzorixService');
  });

  it('returns nothing when nothing matches', () => {
    expect(filterLines(lines, { minLevel: 'V', tag: '', search: 'no-such-text' })).toEqual([]);
  });
});
