const STORAGE_KEY = 'vyzorix.device.fingerprint';

let cached: string | null = null;

function generate(): string {
  if (typeof crypto !== 'undefined') {
    if (typeof crypto.randomUUID === 'function') {
      return crypto.randomUUID();
    }
    if (typeof crypto.getRandomValues === 'function') {
      const bytes = new Uint8Array(16);
      crypto.getRandomValues(bytes);
      return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
    }
  }

  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

export function getDeviceFingerprint(): string {
  if (cached) return cached;

  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored) {
      cached = stored;
      return stored;
    }
  } catch {

    void 0;
  }

  const value = generate();
  try {
    window.localStorage.setItem(STORAGE_KEY, value);
  } catch {

    void 0;
  }
  cached = value;
  return value;
}
