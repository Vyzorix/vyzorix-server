import { useEffect, useRef } from 'react';
import { getAuthMe } from '@/generated-rq/auth/auth-session';
import { useAuthStore } from '@/stores';
import { resolveOnboarding } from '@/hooks/onboarding';

export function useSessionBootstrap(): void {
  const markSessionChecked = useAuthStore((s) => s.markSessionChecked);
  const attempted = useRef(false);

  useEffect(() => {
    if (attempted.current) return;
    attempted.current = true;

    let cancelled = false;
    void (async () => {
      try {
        const me = await getAuthMe();
        if (!cancelled && me) {
          useAuthStore.getState().setFromMeResponse(me);
          void resolveOnboarding(me.id);
        }
      } catch {
        void 0;
      } finally {
        if (!cancelled) markSessionChecked();
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [markSessionChecked]);
}
