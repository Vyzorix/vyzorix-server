import { beforeEach, describe, expect, it, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { afterAuthDestination, resolveOnboarding } from '@/hooks/onboarding';
import { useOnboardingStore } from '@/stores/onboarding-store';
import {
  ONBOARDING_TOTAL_STEPS,
  completeOnboarding,
  readOnboardingStep,
  saveOnboardingStep,
} from '@/lib/onboarding-progress';
import { setupIntegrationTest } from '../helpers/integration-test-setup';

const { server } = setupIntegrationTest();

const USER = 'user-test-1';

function preferences(completed: boolean) {
  return http.get('/v1/me/preferences', () =>
    HttpResponse.json({
      preferences: completed ? { onboarding_completed: true } : {},
      theme: 'dark',
      resolved: {},
      sources: {},
    }),
  );
}

beforeEach(() => {
  window.localStorage.clear();
  useOnboardingStore.setState({ status: 'unknown', userId: null, step: 0 });
});

describe('onboarding redirect', () => {
  it('sends a user with no onboarding record to the welcome flow', async () => {
    server.use(preferences(false));

    await expect(afterAuthDestination(USER)).resolves.toBe('/welcome');
    expect(useOnboardingStore.getState().status).toBe('pending');
    expect(useOnboardingStore.getState().step).toBe(0);
  });

  it('resumes an unfinished flow at the stored step', async () => {
    server.use(preferences(false));
    saveOnboardingStep(USER, 2);

    await expect(afterAuthDestination(USER)).resolves.toBe('/welcome');
    expect(useOnboardingStore.getState().step).toBe(2);
  });

  it('does not ask a user whose record is complete', async () => {
    const request = vi.fn();
    server.use(
      http.get('/v1/me/preferences', () => {
        request();
        return HttpResponse.json({ preferences: {}, theme: 'dark', resolved: {}, sources: {} });
      }),
    );
    completeOnboarding(USER);

    await expect(afterAuthDestination(USER)).resolves.toBe('/app');
    expect(useOnboardingStore.getState().status).toBe('done');
    expect(request).not.toHaveBeenCalled();
  });

  it('trusts the account preference when this browser has no record', async () => {
    server.use(preferences(true));

    await expect(resolveOnboarding(USER)).resolves.toBe(false);
    expect(useOnboardingStore.getState().status).toBe('done');
    expect(readOnboardingStep(USER)).toBe(ONBOARDING_TOTAL_STEPS);
  });

  it('keeps the gate open when the preference lookup fails', async () => {
    server.use(http.get('/v1/me/preferences', () => HttpResponse.json({}, { status: 500 })));

    await expect(resolveOnboarding(USER)).resolves.toBe(true);
  });

  it('does not gate a session with no user', async () => {
    await expect(resolveOnboarding(null)).resolves.toBe(false);
    expect(useOnboardingStore.getState().status).toBe('unknown');
  });
});
