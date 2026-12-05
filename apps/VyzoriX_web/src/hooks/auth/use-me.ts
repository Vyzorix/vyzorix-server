import { useCallback } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { getAuthMe, usePostAuthOrganizationsSelect } from '@/generated-rq/auth/auth-session';
import type { MeResult, OrganizationInfo, SelectOrganizationResult } from '@vyzorix/api-client';
import { useAuthStore } from '@/stores/auth-store';

export function useMe() {
  const setFromMeResponse = useAuthStore((s) => s.setFromMeResponse);
  return {
    data: undefined as MeResult | undefined,

    refetch: useCallback(async () => {
      try {
        const me = await getAuthMe();
        setFromMeResponse(me);
        return me;
      } catch {
        return null;
      }
    }, [setFromMeResponse]),
  };
}

export function useMyOrganizations() {
  return useQueryClient().getQueryData<{ organizations: OrganizationInfo[] }>(['me', 'organizations']) ?? { organizations: [] };
}

export function useSelectOrganization() {
  const setOrganization = useAuthStore((s) => s.setOrganization);
  const setFromMeResponse = useAuthStore((s) => s.setFromMeResponse);
  return usePostAuthOrganizationsSelect({
    mutation: {
      onSuccess: async (org) => {
        const result = org as SelectOrganizationResult;
        setOrganization(result.organization_id ?? null);

        // The login payload does not carry the organisation list, and a role can
        // change after the session starts. Re-read /auth/me so role-dependent UI
        // (the danger zone, member controls) reflects the organisation the
        // person just selected without needing a reload. A failed re-read is not
        // fatal: the selection itself succeeded and the next bootstrap catches up.
        const me = await getAuthMe().catch(() => null);
        if (me) setFromMeResponse(me);
      },
    },
  });
}
