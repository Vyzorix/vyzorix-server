import { describe, it, expect } from 'vitest';
import { getDeviceFingerprint } from '@/lib/device/fingerprint';

describe('getDeviceFingerprint', () => {
  it('returns a stable id and persists it', () => {
    const first = getDeviceFingerprint();
    const second = getDeviceFingerprint();

    expect(first).toBeTruthy();
    expect(second).toBe(first);
    expect(window.localStorage.getItem('vyzorix.device.fingerprint')).toBe(first);
  });
});
