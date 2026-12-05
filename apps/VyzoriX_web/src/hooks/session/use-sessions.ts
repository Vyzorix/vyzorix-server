import type { CurrentSessionResult } from '@vyzorix/api-client';
import { useAuthStore } from '@/stores';
import {
  useGetAuthSession,
  useGetAuthSessions,
  useGetAuthSessionsConcurrent,
  useDeleteAuthSessionsId,
  useDeleteAuthSessions,
  usePostAuthSessionsRevokeAll,
} from '@/generated-rq/sessions/auth-sessions';

export function useSessions() {
  return useGetAuthSessions();
}

export function useCurrentSession(options?: { query?: Record<string, unknown> }) {
  return useGetAuthSession<CurrentSessionResult>(options as never);
}

export function useConcurrentSessions() {
  return useGetAuthSessionsConcurrent();
}

export function useRevokeSession() {
  return useDeleteAuthSessionsId();
}

export function useRevokeAllSessions() {
  return useDeleteAuthSessions();
}

export function useRevokeAllDevices() {
  const clear = useAuthStore((s) => s.clear);

  return usePostAuthSessionsRevokeAll({
    mutation: {
      onSuccess: () => {

        clear();
      },
    },
  });
}
