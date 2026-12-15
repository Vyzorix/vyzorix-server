import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdApprovalsQueryKey,
  getOrganizationsIdApprovals,
  useGetOrganizationsIdApprovals,
  usePostOrganizationsIdApprovals,
  usePostOrganizationsIdApprovalsApprovalIdApprove,
  usePostOrganizationsIdApprovalsApprovalIdReject,
} from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

/** One row of the sensitive-action approval queue. */
export type SensitiveApproval = NonNullable<
  Awaited<ReturnType<typeof getOrganizationsIdApprovals>>['approvals']
>[number];

export function useApprovals(status?: string) {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdApprovals(
    organizationId ?? '',
    status ? { status } : undefined,
    { query: { enabled: Boolean(organizationId) } },
  );

  return {
    approvals: query.data?.approvals ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

function useInvalidateApprovals() {
  const organizationId = useCurrentOrganizationId();
  const queryClient = useQueryClient();

  return () => {
    if (!organizationId) return;
    void queryClient.invalidateQueries({
      queryKey: getGetOrganizationsIdApprovalsQueryKey(organizationId),
    });
  };
}

export function useRequestApproval() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdApprovals();
  const invalidate = useInvalidateApprovals();

  return {
    request: async (action: string, resourceId: string, reason: string) => {
      if (!organizationId) throw new Error('no organization selected');
      const result = await mutation.mutateAsync({
        id: organizationId,
        data: { action, resource_id: resourceId, reason },
      });
      invalidate();

      return result;
    },
    isRequesting: mutation.isPending,
    error: mutation.error,
  };
}

export function useApproveApproval() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdApprovalsApprovalIdApprove();
  const invalidate = useInvalidateApprovals();

  return {
    approve: async (approvalId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await mutation.mutateAsync({ id: organizationId, approvalId });
      invalidate();
    },
    isApproving: mutation.isPending,
    error: mutation.error,
  };
}

export function useRejectApproval() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdApprovalsApprovalIdReject();
  const invalidate = useInvalidateApprovals();

  return {
    reject: async (approvalId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await mutation.mutateAsync({ id: organizationId, approvalId });
      invalidate();
    },
    isRejecting: mutation.isPending,
    error: mutation.error,
  };
}
