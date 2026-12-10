const KEY_PREFIX = 'vyzorix.releaseBanner.';

function parts(version: string): number[] {
  return version
    .trim()
    .replace(/^v/i, '')
    .split(/[.+-]/)
    .map((part) => Number.parseInt(part, 10))
    .map((value) => (Number.isFinite(value) ? value : 0));
}

export function isOlderVersion(device: string, latest: string): boolean {
  const a = parts(device);
  const b = parts(latest);
  const length = Math.max(a.length, b.length);
  for (let index = 0; index < length; index += 1) {
    const left = a[index] ?? 0;
    const right = b[index] ?? 0;
    if (left !== right) return left < right;
  }

  return false;
}

function keyFor(userId: string): string {
  return `${KEY_PREFIX}${userId}`;
}

export function readDismissedRelease(userId: string | null | undefined): string | null {
  if (!userId || typeof window === 'undefined') return null;
  try {
    return window.localStorage.getItem(keyFor(userId));
  } catch {
    return null;
  }
}

export function dismissRelease(userId: string | null | undefined, version: string): void {
  if (!userId || typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(keyFor(userId), version);
  } catch {
    void 0;
  }
}
