import { useQueryClient } from '@tanstack/react-query';
import {
  getOrganizationsIdPrivacyErasureRequests,
  getGetOrganizationsIdPrivacyErasureRequestsQueryKey,
  useGetOrganizationsIdPrivacyErasureRequests,
  usePostOrganizationsIdPrivacyErasureRequestsRequestIdResolve,
} from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

/** One row of the erasure queue, as the API returns it. */
export type ErasureRequest = NonNullable<
  Awaited<ReturnType<typeof getOrganizationsIdPrivacyErasureRequests>>['requests']
>[number];

/** The organisation's erasure queue for an administrator. */
export function useErasureQueue(status?: string) {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdPrivacyErasureRequests(
    organizationId ?? '',
    status ? { status } : undefined,
    { query: { enabled: Boolean(organizationId) } },
  );

  return {
    requests: query.data?.requests ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

export function useResolveErasure() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdPrivacyErasureRequestsRequestIdResolve();
  const queryClient = useQueryClient();

  return {
    resolve: async (requestId: string, status: 'anonymised' | 'rejected', resolution: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await mutation.mutateAsync({ id: organizationId, requestId, data: { status, resolution } });
      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdPrivacyErasureRequestsQueryKey(organizationId),
      });
    },
    isResolving: mutation.isPending,
    error: mutation.error,
  };
}
