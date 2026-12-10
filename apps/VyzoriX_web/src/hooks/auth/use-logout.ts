import { useQueryClient } from '@tanstack/react-query';
import { resetClientState } from '@vyzorix/api-client';
import { usePostAuthLogout } from '@/generated-rq/auth/auth-session';
import { useAuthStore } from '@/stores/auth-store';

export function useLogout(redirectTo?: string) {
  const clear = useAuthStore((s) => s.clear);
  const queryClient = useQueryClient();

  return usePostAuthLogout({
    mutation: {
      onSettled: () => {
        clear();

        queryClient.clear();
        resetClientState();

        if (redirectTo) window.location.assign(redirectTo);
      },
    },
  });
}
