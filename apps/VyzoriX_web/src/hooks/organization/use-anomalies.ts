import { useQueryClient } from '@tanstack/react-query';
import {
  getGetOrganizationsIdAnomaliesQueryKey,
  getOrganizationsIdAnomalies,
  useDeleteOrganizationsIdAnomaliesFindingIdAcknowledge,
  useGetOrganizationsIdAnomalies,
  useGetOrganizationsIdAnomaliesFindings,
  usePostOrganizationsIdAnomaliesFindingIdAcknowledge,
} from '@/generated-rq/permissions/permissions';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useOrgPolicy, useUpdateOrgPolicy } from '@/hooks/organization/use-org-policy';

export type AnomalyFinding = NonNullable<
  Awaited<ReturnType<typeof getOrganizationsIdAnomalies>>['findings']
>[number];

export type AnomalyScanOptions = {
  windowHours?: number;
  includeAcknowledged?: boolean;
};

/**
 * The anomaly scan runs when the administrator asks: the query is disabled until
 * "Scan now" refetches it. An acknowledged finding is omitted unless the caller
 * asks to see expected findings.
 */
export function useAnomalyScan() {
  const organizationId = useCurrentOrganizationId();
  const queryClient = useQueryClient();
  const query = useGetOrganizationsIdAnomalies(organizationId ?? '', undefined, {
    query: { enabled: false, retry: false },
  });

  const params = (options?: AnomalyScanOptions) => ({
    window_hours: options?.windowHours,
    include_acknowledged: options?.includeAcknowledged ? true : undefined,
  });

  return {
    findings: query.data?.findings ?? [],
    scan: async (options?: AnomalyScanOptions) => {
      if (!organizationId) return;
      const queryParams = params(options);
      await queryClient.fetchQuery({
        queryKey: getGetOrganizationsIdAnomaliesQueryKey(organizationId, queryParams),
        queryFn: () => getOrganizationsIdAnomalies(organizationId, queryParams),
        staleTime: 0,
      });
    },
    isScanning: query.isFetching,
    hasScanned: query.data !== undefined,
    error: query.error,
  };
}

/** The persisted findings, so an expected one can be reviewed after it stops firing. */
export function useAnomalyFindings(includeAcknowledged: boolean) {
  const organizationId = useCurrentOrganizationId();
  const query = useGetOrganizationsIdAnomaliesFindings(
    organizationId ?? '',
    { include_acknowledged: includeAcknowledged ? true : undefined },
    { query: { enabled: includeAcknowledged && Boolean(organizationId) } },
  );

  return {
    findings: query.data?.findings ?? [],
    isLoading: query.isLoading,
    error: query.error,
    refetch: query.refetch,
  };
}

function useInvalidateAnomalies() {
  const organizationId = useCurrentOrganizationId();
  const queryClient = useQueryClient();

  return () => {
    if (!organizationId) return;
    // The generated keys carry the query params, so a prefix key cannot match
    // every variant. Match the URL instead: it covers the scan and the list.
    void queryClient.invalidateQueries({
      predicate: (query) =>
        Array.isArray(query.queryKey) &&
        query.queryKey.includes(`/organizations/${organizationId}/anomalies`),
    });
    void queryClient.invalidateQueries({
      predicate: (query) =>
        Array.isArray(query.queryKey) &&
        query.queryKey.includes(`/organizations/${organizationId}/anomalies/findings`),
    });
  };
}

export function useAcknowledgeAnomaly() {
  const organizationId = useCurrentOrganizationId();
  const acknowledgeMutation = usePostOrganizationsIdAnomaliesFindingIdAcknowledge();
  const reopenMutation = useDeleteOrganizationsIdAnomaliesFindingIdAcknowledge();
  const invalidate = useInvalidateAnomalies();

  return {
    acknowledge: async (findingId: string, note: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await acknowledgeMutation.mutateAsync({
        id: organizationId,
        findingId,
        data: { note: note.trim() || undefined },
      });
      invalidate();
    },
    reopen: async (findingId: string) => {
      if (!organizationId) throw new Error('no organization selected');
      await reopenMutation.mutateAsync({ id: organizationId, findingId });
      invalidate();
    },
    isSaving: acknowledgeMutation.isPending || reopenMutation.isPending,
    error: acknowledgeMutation.error ?? reopenMutation.error,
  };
}

const THRESHOLD_DEFAULTS = {
  export_threshold: 5,
  access_threshold: 25,
  unmask_threshold: 3,
  login_gap_minutes: 10,
  window_hours: 24,
};

/**
 * The organisation's anomaly thresholds. Each value is an integer policy; the
 * defaults match the service's own defaults.
 */
export function useAnomalyPolicy() {
  const { policy, defaults, isLoading, isError, error, refetch } = useOrgPolicy();
  const { saveKey, isSaving } = useUpdateOrgPolicy();

  const value = (key: string, fallback: number) => {
    const raw = policy[key] ?? defaults[key];
    const parsed = typeof raw === 'number' ? raw : Number(raw);

    return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
  };

  return {
    exportThreshold: value('anomaly_export_threshold', THRESHOLD_DEFAULTS.export_threshold),
    accessThreshold: value('anomaly_access_threshold', THRESHOLD_DEFAULTS.access_threshold),
    unmaskThreshold: value('anomaly_unmask_threshold', THRESHOLD_DEFAULTS.unmask_threshold),
    loginGapMinutes: value('anomaly_login_gap_minutes', THRESHOLD_DEFAULTS.login_gap_minutes),
    windowHours: value('anomaly_window_hours', THRESHOLD_DEFAULTS.window_hours),
    save: (key: string, value: number) => saveKey(key, value),
    isSaving,
    isLoading,
    isError,
    error,
    refetch,
  };
}
