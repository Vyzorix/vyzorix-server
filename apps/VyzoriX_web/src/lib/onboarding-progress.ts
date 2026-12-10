export const ONBOARDING_TOTAL_STEPS = 4;

const STORAGE_KEY = 'vyzorix.onboarding';

export interface OnboardingRecord {
  step: number;
  updatedAt: number;
  completedAt?: number;
}

type OnboardingRecords = Record<string, OnboardingRecord>;

function clampStep(step: number): number {
  if (!Number.isFinite(step)) return 0;

  return Math.min(ONBOARDING_TOTAL_STEPS, Math.max(0, Math.floor(step)));
}

function readRecords(): OnboardingRecords {
  if (typeof window === 'undefined') return {};
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    const parsed = raw ? (JSON.parse(raw) as unknown) : null;

    return parsed && typeof parsed === 'object' ? (parsed as OnboardingRecords) : {};
  } catch {
    return {};
  }
}

function writeRecords(records: OnboardingRecords): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(records));
  } catch {
    void 0;
  }
}

export function readOnboardingStep(userId: string | null | undefined): number {
  if (!userId) return 0;
  const record = readRecords()[userId];

  return clampStep(record?.step ?? 0);
}

export function saveOnboardingStep(userId: string, step: number): number {
  const next = clampStep(step);
  const records = readRecords();
  const previous = records[userId];
  records[userId] = {
    step: next,
    updatedAt: Date.now(),
    ...(next >= ONBOARDING_TOTAL_STEPS
      ? { completedAt: previous?.completedAt ?? Date.now() }
      : {}),
  };
  writeRecords(records);

  return next;
}

export function completeOnboarding(userId: string): void {
  saveOnboardingStep(userId, ONBOARDING_TOTAL_STEPS);
}

export function isOnboardingPending(userId: string | null | undefined): boolean {
  if (!userId) return false;

  return readOnboardingStep(userId) < ONBOARDING_TOTAL_STEPS;
}
