import { beforeEach, describe, expect, it } from 'vitest';
import {
  ONBOARDING_TOTAL_STEPS,
  completeOnboarding,
  isOnboardingPending,
  readOnboardingStep,
  saveOnboardingStep,
} from '@/lib/onboarding-progress';

const USER = 'user-test-1';

beforeEach(() => {
  window.localStorage.clear();
});

describe('onboarding progress', () => {
  it('treats a user with no record as not started', () => {
    expect(readOnboardingStep(USER)).toBe(0);
    expect(isOnboardingPending(USER)).toBe(true);
  });

  it('ignores a missing user id', () => {
    expect(readOnboardingStep(null)).toBe(0);
    expect(isOnboardingPending(null)).toBe(false);
  });

  it('persists the step per user in the browser', () => {
    saveOnboardingStep(USER, 2);

    expect(readOnboardingStep(USER)).toBe(2);
    expect(readOnboardingStep('someone-else')).toBe(0);
    expect(isOnboardingPending(USER)).toBe(true);
  });

  it('clamps the step to the screen range', () => {
    expect(saveOnboardingStep(USER, -4)).toBe(0);
    expect(saveOnboardingStep(USER, 99)).toBe(ONBOARDING_TOTAL_STEPS);
  });

  it('stops being pending once the last step is completed', () => {
    completeOnboarding(USER);

    expect(readOnboardingStep(USER)).toBe(ONBOARDING_TOTAL_STEPS);
    expect(isOnboardingPending(USER)).toBe(false);
  });

  it('survives a corrupt record', () => {
    window.localStorage.setItem('vyzorix.onboarding', 'not json');

    expect(readOnboardingStep(USER)).toBe(0);
    expect(saveOnboardingStep(USER, 1)).toBe(1);
    expect(readOnboardingStep(USER)).toBe(1);
  });
});
