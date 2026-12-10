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

  return useGetOrganizations({
    query: { staleTime: 0 },
  });
}

export function useCreateOrganization() {
  const queryClient = useQueryClient();
  return usePostOrganizations({
    mutation: {
      onSuccess: (organization) => {

        const merge = (old: { organizations?: Organization[] } | undefined) => ({
          organizations: [
            ...((old?.organizations ?? []).filter((item) => item.id !== organization.id)),
            organization,
          ],
        });

        queryClient.setQueryData(getGetOrganizationsQueryKey(), merge);
        if (organization.id) {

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
