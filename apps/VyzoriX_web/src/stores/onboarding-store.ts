import { createVyzorStore } from '@/lib/state';
import {
  ONBOARDING_TOTAL_STEPS,
  completeOnboarding,
  saveOnboardingStep,
} from '@/lib/onboarding-progress';

export type OnboardingStatus = 'unknown' | 'pending' | 'done';

export interface OnboardingStoreState {
  status: OnboardingStatus;
  userId: string | null;
  step: number;
  resolve: (userId: string, step: number) => void;
  complete: (userId: string) => void;
  saveStep: (step: number) => number;
  reset: () => void;
}

function statusFor(step: number): OnboardingStatus {
  return step >= ONBOARDING_TOTAL_STEPS ? 'done' : 'pending';
}

export const useOnboardingStore = createVyzorStore<OnboardingStoreState>(
  'OnboardingStore',
  (set, get) => ({
    status: 'unknown',
    userId: null,
    step: 0,

    resolve: (userId, step) => set({ userId, step, status: statusFor(step) }),

    complete: (userId) => {
      completeOnboarding(userId);
      set({ userId, step: ONBOARDING_TOTAL_STEPS, status: 'done' });
    },

    saveStep: (step) => {
      const { userId } = get();
      if (!userId) return 0;
      const saved = saveOnboardingStep(userId, step);
      set({ step: saved, status: statusFor(saved) });

      return saved;
    },

    reset: () => set({ status: 'unknown', userId: null, step: 0 }),
  }),
);
