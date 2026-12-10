import { beforeEach, describe, expect, it } from 'vitest';
import { dismissRelease, isOlderVersion, readDismissedRelease } from '@/lib/release-banner';

beforeEach(() => {
  window.localStorage.clear();
});

describe('isOlderVersion', () => {
  it.each([
    ['0.2.9', '0.2.10', true],
    ['0.2.10', '0.2.9', false],
    ['0.2.10', '0.2.10', false],
    ['0.1.0', '1.0.0', true],
    ['v0.2.9', 'v0.2.10', true],
    ['1.2.3', '0.2.10', false],
    ['0.2.9', '0.3', true],
  ])('%s against %s → %s', (device, latest, expected) => {
    expect(isOlderVersion(device, latest)).toBe(expected);
  });
});

describe('release notice dismissal', () => {
  it('remembers the dismissed release per person', () => {
    expect(readDismissedRelease('user-1')).toBeNull();
    dismissRelease('user-1', '0.2.10');
    expect(readDismissedRelease('user-1')).toBe('0.2.10');
    expect(readDismissedRelease('user-2')).toBeNull();
  });

  it('ignores a missing user', () => {
    dismissRelease(null, '0.2.10');
    expect(readDismissedRelease(null)).toBeNull();
  });
});
