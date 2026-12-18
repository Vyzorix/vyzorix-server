import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdAuditExportRequestsQueryKey,
  useGetOrganizationsIdAuditExportRequests,
  useGetOrganizationsIdAuditVerify,
  usePostOrganizationsIdAuditExportRequests,
  usePostOrganizationsIdAuditExportRequestsRequestIdApprove,
} from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useOrgPolicy, useUpdateOrgPolicy } from '@/hooks/organization/use-org-policy';

/**
 * Verifies the organisation's audit chain on demand. It is a query with
 * `enabled: false`, so the check runs when the administrator asks rather than on
 * every page load.
 */
export function useAuditChainVerify() {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdAuditVerify(organizationId ?? '', undefined, {
    query: { enabled: false, retry: false },
  });

  return {
    result: query.data,
    verify: query.refetch,
    isVerifying: query.isFetching,
    error: query.error,
  };
}

export function useAuditExportRequests() {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdAuditExportRequests(organizationId ?? '', undefined, {
    query: { enabled: Boolean(organizationId) },
  });

  return {
    requests: query.data?.requests ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

export function useRequestAuditExport() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdAuditExportRequests();
  const queryClient = useQueryClient();

  return {
    request: async (reason: string) => {
      if (!organizationId) throw new Error('no organization selected');
      const result = await mutation.mutateAsync({ id: organizationId, data: { reason } });
      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdAuditExportRequestsQueryKey(organizationId),
      });

      return result;
    },
    isRequesting: mutation.isPending,
    error: mutation.error,
  };
}

export function useApproveAuditExport() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdAuditExportRequestsRequestIdApprove();
  const queryClient = useQueryClient();

  return {
    approve: async (requestId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await mutation.mutateAsync({ id: organizationId, requestId });
      void queryClient.invalidateQueries({
        queryKey: getGetOrganizationsIdAuditExportRequestsQueryKey(organizationId),
      });
    },
    isApproving: mutation.isPending,
    error: mutation.error,
  };
}

/**
 * The actions the organisation requires a second administrator for. The value is
 * a policy string list; this hook reads it and saves it.
 */
export function useSensitiveApprovalPolicy() {
  const { policy, defaults, isLoading, isError, error, refetch } = useOrgPolicy();
  const { saveKey, isSaving } = useUpdateOrgPolicy();
  const raw = policy['sensitive_action_approvals'] ?? defaults['sensitive_action_approvals'];
  const actions = Array.isArray(raw)
    ? raw.filter((value): value is string => typeof value === 'string')
    : [];

  return {
    actions,
    save: (next: string[]) => saveKey('sensitive_action_approvals', next),
    isSaving,
    isLoading,
    isError,
    error,
    refetch,
  };
}
