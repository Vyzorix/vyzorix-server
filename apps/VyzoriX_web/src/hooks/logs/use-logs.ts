import { useMutation } from '@tanstack/react-query';
import { restClient } from '@vyzorix/api-client';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import {
  getDashboardDeviceImeiLogs,
  useGetDashboardDeviceImeiLogs,
  getGetDashboardDeviceImeiLogsQueryKey,
  useDeleteDashboardDeviceImeiLogs,
} from '@/generated-rq/devices/device-management';
import type { LogListResult } from '@vyzorix/api-client';
import { normalizeDeviceLogList } from './_wire';

export interface LogParams {
  level?: string;
  limit?: number;
  before?: string;
}

export function useDeviceLogs(imei: string | undefined, params?: LogParams) {
  const organizationId = useCurrentOrganizationId();
  const keyParams = { limit: params?.limit, before: params?.before, level: params?.level };
  return useGetDashboardDeviceImeiLogs<LogListResult>(
    imei ?? '',
    keyParams,
    {
      query: {
        queryKey: getGetDashboardDeviceImeiLogsQueryKey(imei ?? '', keyParams),
        enabled: imei !== undefined && imei !== '' && organizationId !== null,
        queryFn: async () => {
const result = await getDashboardDeviceImeiLogs(
  imei!,
  { limit: params?.limit, before: params?.before, level: params?.level },
);
return normalizeDeviceLogList(result, imei!) as unknown as Awaited<ReturnType<typeof getDashboardDeviceImeiLogs>>;

        },
      },
    },
  );
}

export type { LogListResult, LogEntry, LogEventType } from '@vyzorix/api-client';

export function useClearDeviceLogs() {
  return useDeleteDashboardDeviceImeiLogs();
}

export interface FetchedLogs {
  source: string;
  status: string;
  output?: string;
  dispatchId?: string;
  delivery?: string;
  message?: string;
}

export function useFetchDeviceLogs(imei: string | undefined) {
  return useMutation({
    mutationFn: (vars: { source: 'container' | 'logcat'; lines?: number }) =>
      restClient.get<FetchedLogs>(
        `/v1/device/${encodeURIComponent(imei ?? '')}/logs/fetch?source=${vars.source}&lines=${vars.lines ?? 200}`,
      ),
  });
}
