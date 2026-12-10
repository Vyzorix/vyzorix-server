import { describe, expect, it, vi } from 'vitest';
import {
  notifyConsentRequired,
  subscribeConsentRequired,
} from '@/lib/legal/consent-signal';

describe('consent signal', () => {
  it('notifies every subscriber', () => {
    const first = vi.fn();
    const second = vi.fn();
    const unsubscribeFirst = subscribeConsentRequired(first);
    const unsubscribeSecond = subscribeConsentRequired(second);

    notifyConsentRequired();

    expect(first).toHaveBeenCalledTimes(1);
    expect(second).toHaveBeenCalledTimes(1);

    unsubscribeFirst();
    unsubscribeSecond();
  });

  it('stops notifying an unsubscribed listener', () => {
    const listener = vi.fn();
    const unsubscribe = subscribeConsentRequired(listener);
    unsubscribe();

    notifyConsentRequired();

    expect(listener).not.toHaveBeenCalled();
  });

  it('keeps notifying when one listener throws', () => {
    const broken = vi.fn(() => {
      throw new Error('boom');
    });
    const healthy = vi.fn();
    const unsubscribeBroken = subscribeConsentRequired(broken);
    const unsubscribeHealthy = subscribeConsentRequired(healthy);

    expect(() => notifyConsentRequired()).not.toThrow();
    expect(healthy).toHaveBeenCalledTimes(1);

    unsubscribeBroken();
    unsubscribeHealthy();
  });
});
