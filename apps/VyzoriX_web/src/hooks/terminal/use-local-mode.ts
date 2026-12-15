import { useEffect, useRef, useState } from 'react';
import { mintLocalGrant, probeLocal } from '@/lib/terminal/local-mode';

export type LocalMode = 'remote' | 'probing' | 'local';

export function useLocalMode(
  deviceId: string | null,
  enabled: boolean,
  confirmationToken?: () => Promise<string | null>,
  refreshKey = 0,
  approvalId?: string | null,
): LocalMode {
  const [mode, setMode] = useState<LocalMode>('remote');
  const providerRef = useRef(confirmationToken);
  providerRef.current = confirmationToken;

  useEffect(() => {
    if (!deviceId || !enabled) {
      setMode('remote');

      return;
    }

    let cancelled = false;
    setMode('probing');

    void (async () => {
      if (!(await probeLocal())) {
        if (!cancelled) setMode('remote');

        return;
      }
      try {
        const grant = await mintLocalGrant(deviceId, providerRef.current, approvalId);
        if (cancelled) return;
        setMode(grant ? 'local' : 'remote');
      } catch {
        if (!cancelled) setMode('remote');
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [deviceId, enabled, refreshKey, approvalId]);

  return mode;
}
