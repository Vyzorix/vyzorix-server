import { useEffect } from 'react';
import { isStaleChunkError, reloadOnceForStaleChunk } from '@/lib/error';

export function StaleChunkGuard() {
  useEffect(() => {
    const onPreloadError = (event: Event) => {

      if (reloadOnceForStaleChunk()) event.preventDefault();
    };

    const onUnhandledRejection = (event: PromiseRejectionEvent) => {
      if (!isStaleChunkError(event.reason)) return;
      if (reloadOnceForStaleChunk()) event.preventDefault();
    };

    window.addEventListener('vite:preloadError', onPreloadError);
    window.addEventListener('unhandledrejection', onUnhandledRejection);

    return () => {
      window.removeEventListener('vite:preloadError', onPreloadError);
      window.removeEventListener('unhandledrejection', onUnhandledRejection);
    };
  }, []);

  return null;
}
