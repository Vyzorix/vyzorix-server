import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdComplianceConsentsQueryKey,
  getGetOrganizationsIdComplianceDsarQueryKey,
  getOrganizationsIdComplianceDsar,
  getOrganizationsIdComplianceDsarUserId,
  useGetOrganizationsIdComplianceConsents,
  useGetOrganizationsIdComplianceDsar,
  usePostOrganizationsIdComplianceDsar,
  usePostOrganizationsIdComplianceDsarRequestIdFulfil,
  usePostOrganizationsIdComplianceDsarRequestIdReject,
} from '@/generated-rq/permissions/permissions';
import { useGetCompliancePosture, useGetComplianceRegion } from '@/generated-rq/settings/user-settings';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { downloadBlob } from '@/lib/download';
import { useOrgPolicy, useUpdateOrgPolicy } from '@/hooks/organization/use-org-policy';

export { getGetOrganizationsIdComplianceConsentsQueryKey };

/** The organisation's consent ledger. */
export function useConsentLedger() {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdComplianceConsents(organizationId ?? '', {
    query: { enabled: Boolean(organizationId) },
  });

  return {
    records: query.data?.records ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

/**
 * Downloads one member's DSAR bundle as JSON. The request is audited server-side,
 * so it runs only when an administrator asks for a specific member.
 */
export function useDsarDownload() {
  const organizationId = useCurrentOrganizationId();

  return {
    download: async (userId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      const bundle = await getOrganizationsIdComplianceDsarUserId(organizationId, userId);
      downloadBlob(
        JSON.stringify(bundle, null, 2),
        `dsar-${organizationId}-${userId}.json`,
        'application/json',
      );

      return bundle;
    },
  };
}

/**
 * The declarative side of compliance: the region the organisation declares and
 * the regional rules it follows. Both are policy values, not infrastructure
 * changes.
 */
export function useCompliancePolicy() {
  const { policy, defaults, isLoading, isError, error, refetch } = useOrgPolicy();
  const { saveKey, isSaving } = useUpdateOrgPolicy();
  const rawRegion = policy['data_residency_region'] ?? defaults['data_residency_region'];
  const rawRegions = policy['compliance_regions'] ?? defaults['compliance_regions'];
  const rawCountries = policy['compliance_allowed_countries'] ?? defaults['compliance_allowed_countries'];
  const rawSla = policy['dsar_sla_days'] ?? defaults['dsar_sla_days'];
  const rawRetain = policy['erasure_retain_consents'] ?? defaults['erasure_retain_consents'];
  const regions = Array.isArray(rawRegions)
    ? rawRegions.filter((value): value is string => typeof value === 'string')
    : [];
  const countries = Array.isArray(rawCountries)
    ? rawCountries.filter((value): value is string => typeof value === 'string')
    : [];
  const slaDays = typeof rawSla === 'number' ? rawSla : Number(rawSla) || 0;

  return {
    region: typeof rawRegion === 'string' ? rawRegion : '',
    regions,
    countries,
    slaDays,
    retainConsents: rawRetain === true,
    saveRegion: (value: string) => saveKey('data_residency_region', value),
    saveRegions: (value: string[]) => saveKey('compliance_regions', value),
    saveCountries: (value: string[]) => saveKey('compliance_allowed_countries', value),
    saveSla: (value: number) => saveKey('dsar_sla_days', value),
    saveRetainConsents: (value: boolean) => saveKey('erasure_retain_consents', value),
    isSaving,
    isLoading,
    isError,
    error,
    refetch,
  };
}

/** One data-subject access request. */
export type DsarRequest = NonNullable<
  Awaited<ReturnType<typeof getOrganizationsIdComplianceDsar>>['requests']
>[number];

export function useDsarQueue(status?: string) {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdComplianceDsar(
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

function useInvalidateDsar() {
  const organizationId = useCurrentOrganizationId();
  const queryClient = useQueryClient();

  return () => {
    if (!organizationId) return;
    void queryClient.invalidateQueries({
      queryKey: getGetOrganizationsIdComplianceDsarQueryKey(organizationId),
    });
  };
}

export function useRequestDsar() {
  const organizationId = useCurrentOrganizationId();
  const mutation = usePostOrganizationsIdComplianceDsar();
  const invalidate = useInvalidateDsar();

  return {
    request: async (userId: string, reason: string) => {
      if (!organizationId) throw new Error('no organization selected');
      const result = await mutation.mutateAsync({
        id: organizationId,
        data: { user_id: userId, reason },
      });
      invalidate();

      return result;
    },
    isRequesting: mutation.isPending,
    error: mutation.error,
  };
}

export function useResolveDsar() {
  const organizationId = useCurrentOrganizationId();
  const fulfilMutation = usePostOrganizationsIdComplianceDsarRequestIdFulfil();
  const rejectMutation = usePostOrganizationsIdComplianceDsarRequestIdReject();
  const invalidate = useInvalidateDsar();

  return {
    fulfil: async (requestId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      const bundle = await fulfilMutation.mutateAsync({ id: organizationId, requestId });
      downloadBlob(JSON.stringify(bundle, null, 2), `dsar-${requestId}.json`, 'application/json');
      invalidate();

      return bundle;
    },
    reject: async (requestId: string, resolution: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await rejectMutation.mutateAsync({ id: organizationId, requestId, data: { resolution } });
      invalidate();
    },
    isResolving: fulfilMutation.isPending || rejectMutation.isPending,
    error: fulfilMutation.error ?? rejectMutation.error,
  };
}

/** The region this deployment declares, so an admin can see where data is served. */
export function useDeploymentRegion() {
  const query = useGetComplianceRegion({ query: { staleTime: 5 * 60 * 1000 } });

  return { region: query.data?.region ?? '', isLoading: query.isLoading };
}

/** The deployment's public geo posture: region, allow-list and whether the caller is permitted. */
export function useDeploymentPosture() {
  const query = useGetCompliancePosture({ query: { staleTime: 5 * 60 * 1000 } });

  return {
    region: query.data?.region ?? '',
    restricted: query.data?.restricted ?? false,
    allowedCountries: query.data?.allowed_countries ?? [],
    callerCountry: query.data?.caller_country ?? '',
    permitted: query.data?.permitted ?? true,
    isLoading: query.isLoading,
  };
}
