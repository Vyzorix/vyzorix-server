import { useEffect, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useLocalStore } from '@/hooks/_shared';
import { useAuthStore } from '@/stores';
import { hydrateQueryCache, persistQueryCache } from '@/lib/local-store/query-cache';
import {
  bindTerminalOutputStore,
  hydrateTerminalOutput,
  resetTerminalOutputCache,
} from '@/lib/terminal/output-cache';
import { rememberAvatar } from '@/lib/profile/avatar-cache';

export function LocalStoreCacheProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const store = useLocalStore();
  const userId = useAuthStore((s) => s.user?.id ?? null);
  const avatarUrl = useAuthStore((s) => s.user?.avatar_url || null);

  useEffect(() => {
    if (!store) return;

    let cancelled = false;
    let persistence: ReturnType<typeof persistQueryCache> | undefined;

    void (async () => {
      const capability = await store.capability().catch(() => 'unsupported' as const);
      if (cancelled || capability !== 'ready') return;

      bindTerminalOutputStore(store);
      await hydrateTerminalOutput(store);
      await hydrateQueryCache(client, store);
      if (cancelled) return;

      persistence = persistQueryCache(client, store);
    })();

    return () => {
      cancelled = true;
      void persistence?.flush();
      persistence?.dispose();
      bindTerminalOutputStore(null);
      resetTerminalOutputCache();
    };
  }, [client, store]);

  useEffect(() => {
    if (!store || !userId || !avatarUrl) return;
    void rememberAvatar(store, userId, avatarUrl);
  }, [store, userId, avatarUrl]);

  return <>{children}</>;
}
