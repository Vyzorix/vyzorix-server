import { useEffect } from 'react';
import { getMePreferences } from '@/generated-rq/settings/user-settings';
import { useAuthStore } from '@/stores';
import { useOnboardingStore } from '@/stores/onboarding-store';
import {
  ONBOARDING_TOTAL_STEPS,
  isOnboardingPending,
  readOnboardingStep,
} from '@/lib/onboarding-progress';

export type AfterAuthDestination = '/welcome' | '/app';

async function completedOnServer(): Promise<boolean> {
  try {
    const result = await getMePreferences();

    return result?.preferences?.onboarding_completed === true;
  } catch {
    return false;
  }
}

export async function resolveOnboarding(userId?: string | null): Promise<boolean> {
  const id = userId ?? useAuthStore.getState().user?.id ?? null;
  const store = useOnboardingStore.getState();

  if (!id) {
    store.reset();
    return false;
  }
  if (store.userId === id && store.status !== 'unknown') return store.status === 'pending';

  const step = readOnboardingStep(id);
  if (step >= ONBOARDING_TOTAL_STEPS) {
    store.resolve(id, step);
    return false;
  }

  if (await completedOnServer()) {
    store.complete(id);
    return false;
  }

  store.resolve(id, step);

  return isOnboardingPending(id);
}

export async function afterAuthDestination(
  userId?: string | null,
): Promise<AfterAuthDestination> {
  const pending = await resolveOnboarding(userId);

  return pending ? '/welcome' : '/app';
}

export function useOnboardingGate(): void {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  const userId = useAuthStore((s) => s.user?.id ?? null);

  useEffect(() => {
    if (!isAuthenticated || !userId) return;
    void resolveOnboarding(userId);
  }, [isAuthenticated, userId]);
}
