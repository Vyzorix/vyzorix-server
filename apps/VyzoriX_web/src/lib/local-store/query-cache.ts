import type { QueryClient } from '@tanstack/react-query';
import type { LocalStoreRepository, StoredRow } from './repository';

const TABLE = 'query_cache';
const MAX_ROWS = 400;
const FLUSH_DEBOUNCE_MS = 750;

interface CachedQueryRow extends StoredRow {
  key: string;
  queryKey: readonly unknown[];
  data: unknown;
  updatedAt: number;
}

const EXCLUDED_URL_PARTS = [
  '/auth/',
  '/stream',
  '/terminal',
  '/health',
  '/healthz',
  '/metrics',
  '/login',
  '/logout',
  '/csrf',
  '/ws',
  '/download-progress',
];

const EXCLUDED_KEY_PREFIXES = new Set(['auth', 'session', 'me', 'consent']);

export function isCacheableQueryKey(queryKey: readonly unknown[]): boolean {
  const strings = queryKey.filter((part): part is string => typeof part === 'string');
  const url = strings.find((part) => part.startsWith('/'));

  if (url) {
    return !EXCLUDED_URL_PARTS.some((part) => url.includes(part));
  }

  const first = strings[0];
  if (!first || EXCLUDED_KEY_PREFIXES.has(first)) return false;

  if (first === 'legal' && strings[1] === 'pending') return false;

  // Live install progress is a snapshot of the server's in-memory store; a
  // restored copy would show a stale percentage after a reload.
  if (first === 'assets' && strings[1] === 'progress') return false;

  return true;
}

function urlFor(queryKey: readonly unknown[]): string {
  return (
    queryKey.find((part): part is string => typeof part === 'string' && part.startsWith('/')) ?? ''
  );
}

function keyFor(queryKey: readonly unknown[]): string {
  return JSON.stringify(queryKey);
}

async function isReady(store: LocalStoreRepository): Promise<boolean> {
  const capability = await store.capability().catch(() => 'unsupported' as const);
  return capability === 'ready';
}

export async function hydrateQueryCache(
  client: QueryClient,
  store: LocalStoreRepository,
): Promise<number> {
  if (!(await isReady(store))) return 0;

  const rows = await store.select<CachedQueryRow>(TABLE, {
    orderBy: { column: 'updated_at', direction: 'desc' },
    limit: MAX_ROWS,
  });

  let restored = 0;
  for (const row of rows) {
    if (!Array.isArray(row.queryKey) || row.data === undefined) continue;
    if (!isCacheableQueryKey(row.queryKey)) continue;

    const existing = client.getQueryCache().find({ queryKey: row.queryKey, exact: true });
    if (existing && existing.state.dataUpdatedAt >= (row.updatedAt ?? 0)) continue;

    client.setQueryData(row.queryKey, row.data, {
      updatedAt: row.updatedAt ?? Date.now(),
    });
    restored += 1;
  }

  return restored;
}

export interface QueryCachePersistence {

  flush: () => Promise<void>;

  dispose: () => void;
}

export function persistQueryCache(
  client: QueryClient,
  store: LocalStoreRepository,
): QueryCachePersistence {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let disposed = false;
  let flushing = false;

  const snapshot = () =>
    client
      .getQueryCache()
      .getAll()
      .filter((query) => query.state.status === 'success' && isCacheableQueryKey(query.queryKey))
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt)
      .slice(0, MAX_ROWS);

  const flush = async () => {
    if (disposed || flushing) return;
    flushing = true;
    try {
      if (!(await isReady(store))) return;

      const rows = snapshot().map((query) => ({
        key: keyFor(query.queryKey),
        url: urlFor(query.queryKey),
        updated_at: query.state.dataUpdatedAt || Date.now(),
        queryKey: query.queryKey,
        data: query.state.data,
        updatedAt: query.state.dataUpdatedAt || Date.now(),
      }));

      await store.upsert(TABLE, rows);
      await prune(store);
    } finally {
      flushing = false;
    }
  };

  const schedule = () => {
    if (disposed) return;
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => {
      timer = undefined;
      void flush();
    }, FLUSH_DEBOUNCE_MS);
  };

  const unsubscribe = client.getQueryCache().subscribe(schedule);

  schedule();

  return {
    flush,
    dispose: () => {
      disposed = true;
      if (timer) clearTimeout(timer);
      unsubscribe();
    },
  };
}

async function prune(store: LocalStoreRepository): Promise<void> {
  const rows = await store.select<StoredRow>(TABLE, {
    columns: ['key'],
    orderBy: { column: 'updated_at', direction: 'desc' },
    limit: MAX_ROWS * 4,
  });

  const stale = rows
    .slice(MAX_ROWS)
    .map((row) => String(row.key ?? ''))
    .filter((key) => key !== '');

  if (stale.length > 0) await store.deleteByKeys(TABLE, stale);
}
