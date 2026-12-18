import { useQueryClient } from '@tanstack/react-query';
import {
  useDeleteAuthImpersonation,
  useGetAuthImpersonation,
} from '@/generated-rq/auth/auth-session';
import { usePostAuthAdminUsersIdImpersonate } from '@/generated-rq/admin/admin-operations';

export interface ImpersonationState {
  active: boolean;
  actorEmail?: string;
  actorUserId?: string;
  subjectEmail?: string;
  subjectUserId?: string;
  reason?: string;
  expiresAt?: number;
  isLoading: boolean;
}

/**
 * The current session's break-glass state. The banner and the shell read the same
 * query key, so this costs one request per page rather than one per reader.
 */
export function useImpersonation(): ImpersonationState {
  const query = useGetAuthImpersonation({
    query: { staleTime: 30_000, retry: false },
  });

  return {
    active: query.data?.active === true,
    actorEmail: query.data?.actor_email,
    actorUserId: query.data?.actor_user_id,
    subjectEmail: query.data?.subject_email,
    subjectUserId: query.data?.subject_user_id,
    reason: query.data?.reason,
    expiresAt: query.data?.expires_at,
    isLoading: query.isLoading,
  };
}

/**
 * Ends the break-glass session. The server revokes it and re-issues the
 * administrator's own cookie; the reload makes every query run as them again.
 */
export function useEndImpersonation() {
  const mutation = useDeleteAuthImpersonation();
  const queryClient = useQueryClient();

  return {
    end: async () => {
      await mutation.mutateAsync();
      queryClient.clear();
      window.location.assign('/app');
    },
    isEnding: mutation.isPending,
  };
}

/**
 * Starts break-glass as another member. The server replaces the session cookie,
 * so the reload is what switches the console over.
 */
export function useStartImpersonation() {
  const mutation = usePostAuthAdminUsersIdImpersonate();

  return {
    start: async (userId: string, reason: string, ttlMinutes: number) => {
      await mutation.mutateAsync({ id: userId, data: { reason, ttl_minutes: ttlMinutes } });
      window.location.assign('/app');
    },
    isStarting: mutation.isPending,
    error: mutation.error,
  };
}
