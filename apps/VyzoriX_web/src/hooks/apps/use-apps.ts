import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import {
  useGetDeviceImeiApps,
  useGetDeviceImeiAppsName,
  useGetDeviceImeiAppsNameEnv,
  useGetDeviceImeiAppsNameEvents,
  useGetDeviceImeiAppsNameLogs,
  useGetDeviceImeiAppsNameSettings,
} from '@/generated-rq/hosted-apps/hosted-apps';
import {
  appDetailFromWire,
  appEnvFromWire,
  appEventsFromWire,
  appListFromWire,
  appLogsFromWire,
  appSettingsFromWire,
} from './normalize';

const STALE_OBSERVATION_MS = 15_000;

export interface UseAppsOptions {

  refresh?: boolean;
  enabled?: boolean;
}

export function useApps(imei: string | undefined, options: UseAppsOptions = {}) {
  const organizationId = useCurrentOrganizationId();
  const enabled = options.enabled !== false && Boolean(imei) && organizationId !== null;

  return useGetDeviceImeiApps(imei ?? '', options.refresh ? { refresh: true } : undefined, {
    query: {
      enabled,
      staleTime: 10_000,
      refetchInterval: (query) => (query.state.data?.stale ? STALE_OBSERVATION_MS : false),
      select: appListFromWire,
    },
  });
}

export function useApp(imei: string | undefined, name: string | undefined, enabled = true) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceImeiAppsName(imei ?? '', name ?? '', {
    query: {
      enabled: enabled && Boolean(imei) && Boolean(name) && organizationId !== null,
      staleTime: 10_000,
      select: appDetailFromWire,
    },
  });
}

export function useAppLogs(
  imei: string | undefined,
  name: string | undefined,
  lines: number,
  enabled = true,
) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceImeiAppsNameLogs(imei ?? '', name ?? '', { lines }, {
    query: {
      enabled: enabled && Boolean(imei) && Boolean(name) && organizationId !== null,
      staleTime: 5_000,
      retry: false,
      select: appLogsFromWire,
    },
  });
}

export function useAppEvents(
  imei: string | undefined,
  name: string | undefined,
  limit = 50,
  enabled = true,
) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceImeiAppsNameEvents(imei ?? '', name ?? '', { limit }, {
    query: {
      enabled: enabled && Boolean(imei) && Boolean(name) && organizationId !== null,
      staleTime: 5_000,
      retry: false,
      select: appEventsFromWire,
    },
  });
}

export function useAppEnv(imei: string | undefined, name: string | undefined, enabled = true) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceImeiAppsNameEnv(imei ?? '', name ?? '', {
    query: {
      enabled: enabled && Boolean(imei) && Boolean(name) && organizationId !== null,
      staleTime: 5_000,
      retry: false,
      select: appEnvFromWire,
    },
  });
}

export function useAppSettings(
  imei: string | undefined,
  name: string | undefined,
  enabled = true,
) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceImeiAppsNameSettings(imei ?? '', name ?? '', {
    query: {
      enabled: enabled && Boolean(imei) && Boolean(name) && organizationId !== null,
      staleTime: 30_000,
      retry: false,
      select: appSettingsFromWire,
    },
  });
}
