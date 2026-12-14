import {
  useGetTelemetryHistory,
  useGetTelemetryLatestDeviceId,
  useGetTelemetryStatsDeviceId,
  useGetTelemetryHistoryExport,
  useGetTelemetryEstate,
  useDeleteTelemetryDeviceDeviceId,
  getGetTelemetryHistoryQueryKey,
  getGetTelemetryLatestDeviceIdQueryKey,
  getGetTelemetryStatsDeviceIdQueryKey,
  getGetTelemetryHistoryExportQueryKey,
  getGetTelemetryEstateQueryKey,
} from '@/generated-rq/telemetry/device-telemetry';

export function useTelemetryHistory(deviceId: string | undefined, params?: { start?: number; end?: number; limit?: number }) {
  const keyParams = { deviceId: deviceId ?? '', startTime: params?.start, endTime: params?.end, limit: params?.limit };
  return useGetTelemetryHistory(
    keyParams,
    {
      query: {
        queryKey: getGetTelemetryHistoryQueryKey(keyParams),
        enabled: deviceId !== undefined,
      },
    },
  );
}

export function useLatestTelemetry(deviceId: string | undefined, enabled = true) {
  return useGetTelemetryLatestDeviceId(
    deviceId ?? '',
    {
      query: {
        queryKey: getGetTelemetryLatestDeviceIdQueryKey(deviceId ?? ''),
        enabled: enabled && deviceId !== undefined,
      },
    },
  );
}

export function useTelemetryStats(deviceId: string | undefined, enabled = true) {
  return useGetTelemetryStatsDeviceId(
    deviceId ?? '',
    {
      query: {
        queryKey: getGetTelemetryStatsDeviceIdQueryKey(deviceId ?? ''),
        enabled: enabled && deviceId !== undefined,
      },
    },
  );
}

export function useExportTelemetry(deviceId: string | undefined) {
  const keyParams = { deviceId: deviceId ?? '' };
  return useGetTelemetryHistoryExport(
    keyParams,
    {
      query: {
        queryKey: getGetTelemetryHistoryExportQueryKey(keyParams),
        enabled: deviceId !== undefined,
      },
    },
  );
}

export function useEstateTelemetry() {
  return useGetTelemetryEstate({
    query: {
      queryKey: getGetTelemetryEstateQueryKey(),
      staleTime: 10_000,
    },
  });
}

export function useClearTelemetry() {
  return useDeleteTelemetryDeviceDeviceId();
}

export type { EstateTelemetryEntry, TelemetryHistoryEntry } from '@vyzorix/api-client';
