import { useCallback, useEffect, useRef, useState } from 'react';
import { listDirectory, type FsEntry } from '@/hooks/files/use-files';
import { useLocalStore } from '@/hooks/_shared';
import { readCachedDirectory, writeCachedDirectory } from '@/lib/files/fs-cache';

export interface DirectoryState {
  entries: FsEntry[];
  loading: boolean;
  busy: boolean;
  listError: unknown;
  actionError: unknown;
  refreshKey: number;
  truncated: boolean;
  refresh: () => Promise<void>;
  run: (action: () => Promise<void>) => Promise<boolean>;
  clearActionError: () => void;
}

export function useDirectory(deviceId: string, cwd: string): DirectoryState {
  const store = useLocalStore();
  const [entries, setEntries] = useState<FsEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [listError, setListError] = useState<unknown>(null);
  const [actionError, setActionError] = useState<unknown>(null);
  const [refreshKey, setRefreshKey] = useState(0);
  const [truncated, setTruncated] = useState(false);
  const requestId = useRef(0);

  const load = useCallback(async () => {
    const id = requestId.current + 1;
    requestId.current = id;
    setLoading(true);
    setListError(null);
    try {
      const listing = await listDirectory(deviceId, cwd);
      if (requestId.current === id) {
        setEntries(listing.entries);
        setTruncated(listing.truncated);
        if (store) void writeCachedDirectory(store, deviceId, cwd, listing);
      }
    } catch (error) {
      if (requestId.current === id) {

        setListError(error);
      }
    } finally {
      if (requestId.current === id) setLoading(false);
    }
  }, [deviceId, cwd, store]);

  useEffect(() => {
    if (!store) return;

    let cancelled = false;
    void readCachedDirectory(store, deviceId, cwd).then((cached) => {
      if (!cancelled && cached) {
        setEntries(cached.entries);
        setTruncated(cached.truncated);
      }
    });

    return () => {
      cancelled = true;
    };
  }, [store, deviceId, cwd]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const onFocus = () => void load();
    const onVisible = () => {
      if (document.visibilityState === 'visible') void load();
    };
    window.addEventListener('focus', onFocus);
    document.addEventListener('visibilitychange', onVisible);

    return () => {
      window.removeEventListener('focus', onFocus);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [load]);

  const refresh = useCallback(async () => {
    await load();
    setRefreshKey((value) => value + 1);
  }, [load]);

  const run = useCallback(
    async (action: () => Promise<void>) => {
      setBusy(true);
      setActionError(null);
      try {
        await action();
        await load();
        setRefreshKey((value) => value + 1);
        return true;
      } catch (error) {
        setActionError(error);
        return false;
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  return {
    entries,
    loading,
    busy,
    listError,
    actionError,
    refreshKey,
    truncated,
    refresh,
    run,
    clearActionError: () => setActionError(null),
  };
}
