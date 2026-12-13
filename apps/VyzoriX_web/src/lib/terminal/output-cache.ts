import type { LocalStoreRepository } from '@/lib/local-store';

const MAX_BYTES = 256 * 1024;
const STORE_TABLE = 'terminal_output';
const STORAGE_PREFIX = 'vyzorix.terminal.output.';
const PERSIST_DEBOUNCE_MS = 500;

const buffers = new Map<string, Uint8Array>();
const timers = new Map<string, ReturnType<typeof setTimeout>>();
const pending = new Set<string>();

let boundStore: LocalStoreRepository | null = null;

function concat(existing: Uint8Array | undefined, chunk: Uint8Array): Uint8Array {
  if (!existing || existing.length === 0) return chunk.slice();
  const next = new Uint8Array(existing.length + chunk.length);
  next.set(existing, 0);
  next.set(chunk, existing.length);
  return next;
}

function toBase64(bytes: Uint8Array): string {
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

function fromBase64(value: string): Uint8Array | null {
  try {
    const binary = atob(value);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
    return bytes;
  } catch {
    return null;
  }
}

function readStored(sessionId: string): Uint8Array | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.sessionStorage.getItem(STORAGE_PREFIX + sessionId);
    return raw ? fromBase64(raw) : null;
  } catch {
    return null;
  }
}

function writeStored(sessionId: string, bytes: Uint8Array): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.setItem(STORAGE_PREFIX + sessionId, toBase64(bytes));
  } catch {}
}

function schedulePersist(sessionId: string): void {
  pending.add(sessionId);
  if (timers.has(sessionId)) return;

  timers.set(
    sessionId,
    setTimeout(() => {
      timers.delete(sessionId);
      if (!pending.delete(sessionId)) return;

      const bytes = buffers.get(sessionId);
      if (!bytes) return;

      writeStored(sessionId, bytes);
      if (boundStore) {
        void boundStore.upsert(STORE_TABLE, [
          {
            session_id: sessionId,
            updated_at: Date.now(),
            output: toBase64(bytes),
          },
        ]);
      }
    }, PERSIST_DEBOUNCE_MS),
  );
}

export function appendTerminalOutput(sessionId: string, chunk: Uint8Array): void {
  if (!sessionId || chunk.length === 0) return;

  let next = concat(buffers.get(sessionId), chunk);
  if (next.length > MAX_BYTES) {
    let start = next.length - MAX_BYTES;
    const newline = next.indexOf(0x0a, start);
    if (newline >= 0) start = newline + 1;
    next = next.slice(start);
  }
  buffers.set(sessionId, next);
  schedulePersist(sessionId);
}

export function getTerminalOutput(sessionId: string): Uint8Array | null {
  const value = buffers.get(sessionId);
  if (value && value.length > 0) return value;

  const stored = readStored(sessionId);
  if (stored) {
    buffers.set(sessionId, stored);
    return stored;
  }

  return null;
}

export function clearTerminalOutput(sessionId: string): void {
  buffers.delete(sessionId);
  pending.delete(sessionId);

  const timer = timers.get(sessionId);
  if (timer) {
    clearTimeout(timer);
    timers.delete(sessionId);
  }

  try {
    window.sessionStorage.removeItem(STORAGE_PREFIX + sessionId);
  } catch {
    void 0;
  }

  if (boundStore) void boundStore.deleteByKeys(STORE_TABLE, [sessionId]);
}

export function bindTerminalOutputStore(store: LocalStoreRepository | null): void {
  boundStore = store;
}

export async function hydrateTerminalOutput(store: LocalStoreRepository): Promise<number> {
  const rows = await store.select<{ session_id?: string; output?: string }>(STORE_TABLE, {
    limit: 64,
  });

  let restored = 0;
  for (const row of rows) {
    const sessionId = String(row.session_id ?? '');
    const output = typeof row.output === 'string' ? fromBase64(row.output) : null;
    if (!sessionId || !output || output.length === 0) continue;

    const existing = buffers.get(sessionId);
    if (existing && existing.length >= output.length) continue;

    buffers.set(sessionId, output);
    writeStored(sessionId, output);
    restored += 1;
  }

  return restored;
}

export function resetTerminalOutputCache(): void {
  for (const timer of timers.values()) clearTimeout(timer);
  timers.clear();
  pending.clear();
  buffers.clear();

  if (typeof window === 'undefined') return;
  try {
    for (let index = window.sessionStorage.length - 1; index >= 0; index -= 1) {
      const key = window.sessionStorage.key(index);
      if (key?.startsWith(STORAGE_PREFIX)) window.sessionStorage.removeItem(key);
    }
  } catch {
    void 0;
  }
}
