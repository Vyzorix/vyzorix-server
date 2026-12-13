import { describe, it, expect } from 'vitest';
import { QueryClient } from '@tanstack/react-query';
import type { LocalStoreRepository, StoredRow } from '@/lib/local-store';
import {
  hydrateQueryCache,
  isCacheableQueryKey,
  persistQueryCache,
} from '@/lib/local-store/query-cache';

function memoryStore(): LocalStoreRepository {
  const tables = new Map<string, Map<string, StoredRow>>();

  const table = (name: string) => {
    let rows = tables.get(name);
    if (!rows) {
      rows = new Map();
      tables.set(name, rows);
    }
    return rows;
  };

  return {
    capability: async () => 'ready',
    open: async () => true,
    isWriter: () => true,
    select: async <T>(name: string, options: { columns?: string[]; orderBy?: { column: string; direction: 'asc' | 'desc' }; limit?: number } = {}) => {
      let rows = [...table(name).values()];
      if (options.orderBy) {
        const { column, direction } = options.orderBy;
        rows.sort(
          (a, b) =>
            (Number(a[column] ?? 0) - Number(b[column] ?? 0)) * (direction === 'asc' ? 1 : -1),
        );
      }
      if (options.limit) rows = rows.slice(0, options.limit);
      if (options.columns) {
        rows = rows.map((row) => Object.fromEntries(options.columns!.map((c) => [c, row[c]])));
      }
      return rows as T[];
    },
    count: async () => 0,
    upsert: async (name, rows) => {
      for (const row of rows) {
        table(name).set(String(row.key ?? row.id ?? ''), row as StoredRow);
      }
    },
    deleteByKeys: async (name, keys) => {
      for (const key of keys) table(name).delete(String(key));
    },
    evictExpired: async () => 0,
    cursor: async () => null,
    setCursor: async () => {},
    clear: async () => {
      tables.clear();
    },
    close: async () => {},
  };
}

describe('isCacheableQueryKey', () => {
  it('keeps resource queries', () => {
    expect(isCacheableQueryKey(['org-1', '/devices'])).toBe(true);
    expect(isCacheableQueryKey(['org-1', '/updates/versions', 'all'])).toBe(true);
    expect(isCacheableQueryKey(['legal', 'public'])).toBe(true);
  });

  it('drops auth, session, terminal and pending-consent queries', () => {
    expect(isCacheableQueryKey(['auth', 'session'])).toBe(false);
    expect(isCacheableQueryKey(['me'])).toBe(false);
    expect(isCacheableQueryKey(['org-1', '/device/imei/terminal'])).toBe(false);
    expect(isCacheableQueryKey(['legal', 'pending'])).toBe(false);
    expect(isCacheableQueryKey(['org-1', '/healthz'])).toBe(false);
  });
});

describe('query cache persistence', () => {
  it('persists cacheable queries and restores them into a new client', async () => {
    const store = memoryStore();
    const client = new QueryClient();

    client.setQueryData(['org-1', '/devices'], [{ id: 'd1' }]);
    client.setQueryData(['auth', 'session'], { secret: true });

    const persistence = persistQueryCache(client, store);
    await persistence.flush();
    persistence.dispose();

    const restored = new QueryClient();
    const count = await hydrateQueryCache(restored, store);

    expect(count).toBe(1);
    expect(restored.getQueryData(['org-1', '/devices'])).toEqual([{ id: 'd1' }]);
    expect(restored.getQueryData(['auth', 'session'])).toBeUndefined();
  });
});
