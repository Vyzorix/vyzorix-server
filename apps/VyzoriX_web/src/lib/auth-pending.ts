export interface PendingConsent {
  kind: string;
  version: string;
}

const CONSENTS_KEY = 'vyzorix.pendingConsents';
const INVITE_KEY = 'vyzorix.pendingInvite';

function readJson<T>(key: string): T | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.sessionStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

export function readPendingConsents(): PendingConsent[] {
  const value = readJson<PendingConsent[]>(CONSENTS_KEY);

  return Array.isArray(value) ? value : [];
}

export function writePendingConsents(consents: PendingConsent[]): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.setItem(CONSENTS_KEY, JSON.stringify(consents));
  } catch {
    void 0;
  }
}

export function clearPendingConsents(): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.removeItem(CONSENTS_KEY);
  } catch {
    void 0;
  }
}

export function readPendingInvite(): string | null {
  if (typeof window === 'undefined') return null;

  return window.sessionStorage.getItem(INVITE_KEY);
}

export function writePendingInvite(token: string): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.setItem(INVITE_KEY, token);
  } catch {
    void 0;
  }
}

export function clearPendingInvite(): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.removeItem(INVITE_KEY);
  } catch {
    void 0;
  }
}
