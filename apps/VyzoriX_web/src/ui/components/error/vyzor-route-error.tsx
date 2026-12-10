import { type ReactNode, useEffect, useState } from 'react';
import { classifyRouteError, isStaleChunkError, reloadOnceForStaleChunk } from '@/lib/error';
import { VyzorErrorFallback, VyzorUpdatingSurface } from './vyzor-error-fallback';

interface VyzorRouteErrorProps {
  error: unknown;
}

export function VyzorRouteError({ error }: VyzorRouteErrorProps): ReactNode {
  const classification = classifyRouteError(error);
  const stale = classification.category === 'stale';
  const [reloading, setReloading] = useState(false);

  useEffect(() => {
    if (stale && reloadOnceForStaleChunk()) setReloading(true);
  }, [stale]);

  if (reloading) return <VyzorUpdatingSurface />;

  const message = stale
    ? undefined
    : error instanceof Error
      ? error.message
      : typeof error === 'string'
        ? error
        : classification.category === 'route'
          ? 'The page you are looking for does not exist.'
          : 'An error occurred while loading this page.';

  return <VyzorErrorFallback classification={classification} message={message} />;
}

export { isStaleChunkError };
