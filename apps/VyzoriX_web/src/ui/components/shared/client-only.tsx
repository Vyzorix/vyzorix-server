import { useEffect, useState } from 'react';
import { LoadingPlaceholder } from '@vyzorix/ui';

export function ClientOnly({
  children,
  fallback,
}: {
  children: React.ReactNode;
  fallback?: React.ReactNode;
}) {
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  if (!mounted) {
    return <>{fallback ?? <LoadingPlaceholder text="Loading…" />}</>;
  }

  return <>{children}</>;
}
