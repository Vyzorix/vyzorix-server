import { describe, it, expect } from 'vitest';
import { formatIdleTimeout, parseIdleTimeout } from '@/lib/session/idle-timeout';

describe('parseIdleTimeout', () => {
  it.each([
    ['30 secs', 1],
    ['45 seconds', 1],
    ['15 minutes', 15],
    ['90 min', 90],
    ['2 hrs', 120],
    ['1 hour', 60],
    ['1 day', 1440],
    ['3 days', 4320],
    ['1 month', 43200],
    ['3 months', 129600],
  ])('parses %s to %d minutes', (input, expected) => {
    expect(parseIdleTimeout(input)).toBe(expected);
  });

  it.each(['', 'soon', '2 weeks', '0 minutes', '-5 minutes', '999 months'])(
    'rejects %s',
    (input) => {
      expect(parseIdleTimeout(input)).toBeNull();
    },
  );
});

describe('formatIdleTimeout', () => {
  it.each([
    [0, 'Never'],
    [1, '1 minute'],
    [30, '30 minutes'],
    [60, '1 hour'],
    [360, '6 hours'],
    [1440, '1 day'],
    [43200, '1 month'],
    [129600, '3 months'],
  ])('formats %d as %s', (minutes, expected) => {
    expect(formatIdleTimeout(minutes)).toBe(expected);
  });
});
