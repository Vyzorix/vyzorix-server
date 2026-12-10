const RELOAD_KEY = 'vyzorix.staleChunkReload';
const RELOAD_WINDOW_MS = 15_000;

const CHUNK_MESSAGE_PATTERNS = [
  /failed to fetch dynamically imported module/i,
  /error loading dynamically imported module/i,
  /importing a module script failed/i,
  /loading chunk [\w-]+ failed/i,
  /unable to preload css/i,
];

export function isStaleChunkError(error: unknown): boolean {
  if (error == null) return false;

  const message =
    error instanceof Error ? error.message : typeof error === 'string' ? error : '';

  if (error instanceof Error && error.name === 'ChunkLoadError') return true;

  return CHUNK_MESSAGE_PATTERNS.some((pattern) => pattern.test(message));
}

export function claimStaleChunkReload(now: number = Date.now()): boolean {
  if (typeof window === 'undefined') return false;
  try {
    const raw = window.sessionStorage.getItem(RELOAD_KEY);
    const previous = raw ? (JSON.parse(raw) as { at?: unknown }) : null;
    if (previous && typeof previous.at === 'number' && now - previous.at < RELOAD_WINDOW_MS) {
      return false;
    }
    window.sessionStorage.setItem(RELOAD_KEY, JSON.stringify({ at: now }));

    return true;
  } catch {
    return false;
  }
}

export function reloadOnceForStaleChunk(): boolean {
  if (!claimStaleChunkReload()) return false;
  window.location.reload();

  return true;
}
