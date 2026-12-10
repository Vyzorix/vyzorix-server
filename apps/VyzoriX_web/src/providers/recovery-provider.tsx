import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { getAuthMe } from '@/generated-rq/auth/auth-session';
import { useAuthStore } from '@/stores';

export function RecoveryProvider() {
  const queryClient = useQueryClient();

  useEffect(() => {
    let running = false;

    const recover = async () => {
      if (running) return;
      running = true;

      try {
        const me = await getAuthMe();
        if (me) useAuthStore.getState().setFromMeResponse(me);
      } catch {} finally {
        running = false;
      }

      await queryClient.invalidateQueries();
    };

    const onOnline = () => void recover();
    const onVisibility = () => {
      if (document.visibilityState === 'visible') void recover();
    };

    window.addEventListener('online', onOnline);
    document.addEventListener('visibilitychange', onVisibility);

    return () => {
      window.removeEventListener('online', onOnline);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [queryClient]);

  return null;
}
