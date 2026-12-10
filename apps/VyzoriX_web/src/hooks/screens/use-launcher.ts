import { useMutation, useQuery } from '@tanstack/react-query';
import { localApi } from '@/lib/screens/local-api';

export interface LauncherApp {
  packageName: string;
  label: string;
  versionName: string;
  versionCode: number;
  system: boolean;
  enabled: boolean;
  sourceDir: string;
  splitSourceDirs: string[];
  launchable: boolean;
  launcherActivity: string;
  iconAvailable: boolean;
}

export interface LauncherAppsResponse {
  packages: LauncherApp[];
  count: number;
  totalAvailable: number;
  truncated: boolean;
  tier: number;
}

export interface AppActivity {
  name: string;
  label: string;
  exported: boolean;
  enabled: boolean;
  launcher: boolean;
  main: boolean;
  launchMode: string;
  permission: string;
  rootOnly: boolean;
  launchable: boolean;
}

export interface AppActivitiesResponse {
  package: string;
  activities: AppActivity[];
  count: number;
  tier: number;
}

export interface LaunchResult {
  result: string;
  package: string;
  activity: string;
  tier: number;
  displayId?: number;
  screenId?: string;
  notificationId?: number | null;
  detail?: string;
}

export function useLauncherApps(
  deviceId: string | null,
  enabled: boolean,
  query: string,
  filter: string,
) {
  return useQuery({
    queryKey: ['launcher-apps', deviceId, query, filter],
    queryFn: () =>
      localApi<LauncherAppsResponse>(deviceId as string, 'launcher_apps', {
        limit: '500',
        query,
        filter,
      }),
    enabled: Boolean(deviceId) && enabled,
    staleTime: 30_000,
  });
}

export function useAppActivities(deviceId: string | null, packageName: string | null) {
  return useQuery({
    queryKey: ['app-activities', deviceId, packageName],
    queryFn: () =>
      localApi<AppActivitiesResponse>(deviceId as string, 'app_activities', {
        package: packageName as string,
      }),
    enabled: Boolean(deviceId && packageName),
    staleTime: 30_000,
  });
}

export function useLaunchApp(deviceId: string) {
  return useMutation({
    mutationFn: (args: { package: string; activity?: string; screenId?: string }) => {
      const payload: Record<string, string> = { package: args.package };
      if (args.activity) payload.activity = args.activity;
      if (args.screenId) payload.screenId = args.screenId;

      return localApi<LaunchResult>(
        deviceId,
        args.screenId ? 'app_launch_display' : 'app_launch',
        payload,
      );
    },
  });
}
