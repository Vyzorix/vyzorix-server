import { useEffect, useState } from 'react';
import { useAuthStore } from '@/stores';

export type DocHintStage = 'new' | 'returning' | 'familiar';

export interface DocHintAudience {
  stage: DocHintStage;
  days: number;
  visits: number;
}

interface DocHintProfile {
  firstSeen: number;
  lastSeen: number;
  visits: number;
}

const STORAGE_PREFIX = 'vyzorix.doc-hints.';
const DAY_MS = 86_400_000;
const NEW_DAYS = 7;
const FAMILIAR_DAYS = 30;
const NEW_VISITS = 3;

function readProfile(key: string): DocHintProfile | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.localStorage.getItem(key);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<DocHintProfile>;
    if (typeof parsed.firstSeen !== 'number') return null;

    return {
      firstSeen: parsed.firstSeen,
      lastSeen: typeof parsed.lastSeen === 'number' ? parsed.lastSeen : parsed.firstSeen,
      visits: typeof parsed.visits === 'number' ? parsed.visits : 1,
    };
  } catch {
    return null;
  }
}

function writeProfile(key: string, profile: DocHintProfile): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(key, JSON.stringify(profile));
  } catch {}
}

export function docHintStage(firstSeen: number, visits: number, now = Date.now()): DocHintStage {
  const days = Math.floor((now - firstSeen) / DAY_MS);
  if (days < NEW_DAYS || visits < NEW_VISITS) return 'new';

  return days < FAMILIAR_DAYS ? 'returning' : 'familiar';
}

export function useDocHintAudience(): DocHintAudience {
  const userId = useAuthStore((state) => (state.user as { id?: string } | undefined)?.id) ?? 'anonymous';
  const [audience, setAudience] = useState<DocHintAudience>({
    stage: 'returning',
    days: 0,
    visits: 0,
  });

  useEffect(() => {
    if (typeof window === 'undefined') return;
    const key = `${STORAGE_PREFIX}${userId}`;
    const now = Date.now();
    const stored = readProfile(key);
    const profile: DocHintProfile = stored ?? { firstSeen: now, lastSeen: now, visits: 0 };
    profile.lastSeen = now;
    profile.visits += 1;
    writeProfile(key, profile);

    setAudience({
      stage: docHintStage(profile.firstSeen, profile.visits, now),
      days: Math.floor((now - profile.firstSeen) / DAY_MS),
      visits: profile.visits,
    });
  }, [userId]);

  return audience;
}

export function pickDocHint<T>(value: T | T[] | undefined): T | undefined {
  if (value === undefined) return undefined;
  if (!Array.isArray(value)) return value;
  if (value.length === 0) return undefined;

  return value[Math.floor(Date.now() / DAY_MS) % value.length];
}
