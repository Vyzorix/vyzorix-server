import { useQueryClient } from "@tanstack/react-query";
import type { Organization } from "@vyzorix/api-client";
import {
  getGetOrganizationsIdQueryKey,
  getGetOrganizationsQueryKey,
  useDeleteOrganizationsId,
  useGetOrganizations,
  useGetOrganizationsId,
  usePatchOrganizationsId,
  usePostOrganizations,
  usePostOrganizationsIdPause,
  usePostOrganizationsIdResume,
} from "@/generated-rq/organizations/organization-management";

/**
 * Every organisation mutation returns the updated `Organization`, but orval's
 * automatic invalidation only covers the list query (the detail key needs an
 * id, so it cannot be named in `mutationInvalidates`). Without this the
 * settings page keeps rendering the cached detail — pausing an organisation
 * only flips the UI after a reload.
 */
function useOrganizationCache() {
  const queryClient = useQueryClient();

  return {
    apply: (organization: Organization, id: string) => {
      queryClient.setQueryData(getGetOrganizationsIdQueryKey(id), organization);
      void queryClient.invalidateQueries({ queryKey: getGetOrganizationsIdQueryKey(id) });
      void queryClient.invalidateQueries({ queryKey: getGetOrganizationsQueryKey() });
    },
    forget: (id: string) => {
      queryClient.removeQueries({ queryKey: getGetOrganizationsIdQueryKey(id) });
      void queryClient.invalidateQueries({ queryKey: getGetOrganizationsQueryKey() });
    },
  };
}

export function useOrganizations() {
  // The organisation list drives the picker and the paused/active state. A
  // hydrated or 30s-stale snapshot is not good enough after another admin
  // changes it, so always re-read on mount.
  return useGetOrganizations({
    query: { staleTime: 0 },
  });
}

export function useCreateOrganization() {
  const queryClient = useQueryClient();
  return usePostOrganizations({
    mutation: {
      onSuccess: (organization) => {
        // Seed the list before the create page selects the new organisation and
        // navigates. Without this the gate can read the old empty list while the
        // invalidation refetch is in flight and show the create surface again.
        const merge = (old: { organizations?: Organization[] } | undefined) => ({
          organizations: [
            ...((old?.organizations ?? []).filter((item) => item.id !== organization.id)),
            organization,
          ],
        });

        queryClient.setQueryData(getGetOrganizationsQueryKey(), merge);
        if (organization.id) {
          // The list query is org-scoped: after selection its key gains the new
          // organisation id as the first element.
          queryClient.setQueryData([organization.id, '/organizations'], merge);
        }
      },
    },
  });
}

export function useOrganization(id: string | undefined) {
  return useGetOrganizationsId(id ?? "", {
    query: {
      enabled: id !== undefined,
      staleTime: 0,
    },
  });
}

export function useUpdateOrganization() {
  const cache = useOrganizationCache();
  return usePatchOrganizationsId({
    mutation: {
      onSuccess: (organization, variables) => cache.apply(organization, variables.id),
    },
  });
}

export function useDeleteOrganization() {
  const cache = useOrganizationCache();
  return useDeleteOrganizationsId({
    mutation: {
      onSuccess: (_result, variables) => cache.forget(variables.id),
    },
  });
}

export function usePauseOrganization() {
  const cache = useOrganizationCache();
  return usePostOrganizationsIdPause({
    mutation: {
      onSuccess: (organization, variables) => cache.apply(organization, variables.id),
    },
  });
}

export function useResumeOrganization() {
  const cache = useOrganizationCache();
  return usePostOrganizationsIdResume({
    mutation: {
      onSuccess: (organization, variables) => cache.apply(organization, variables.id),
    },
  });
}

export function useOrgLifecycleChange() {
  const pause = usePauseOrganization();
  const resume = useResumeOrganization();

  return {
    setPaused: async (orgId: string, paused: boolean) => {
      if (paused) {
        await pause.mutateAsync({ id: orgId });
      } else {
        await resume.mutateAsync({ id: orgId });
      }
    },
    isPausing: pause.isPending,
    isResuming: resume.isPending,
  };
}
