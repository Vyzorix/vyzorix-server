import { restClient } from '@vyzorix/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

export interface ReleaseAsset {
  name: string;
  kind: string;
  arch: string;
  size: number;
  sha256: string;
  download_url: string;
  content_type: string;
}

export interface Release {
  tag: string;
  name: string;
  body: string;
  published_at: string;
  prerelease: boolean;
  assets: ReleaseAsset[];
}

export interface ReleaseList {
  releases: Release[];
  fetched_at?: string;
}

export interface DeviceAsset {
  kind: string;
  name: string;
  version: string;
  sha256: string;
  arch: string;
  state: string;
  installedAt: number;
}

export interface DeviceAssetsResult {
  deviceId: string;
  assets: DeviceAsset[];
}

export interface AdoptionRow {
  kind: string;
  sha256: string;
  installed: number;
  total: number;
  behind: number;
}

export interface AdoptionResult {
  adoption: AdoptionRow[];
}

export function useReleaseAssets() {
  return useQuery({
    queryKey: ['assets', 'releases'],
    queryFn: () => restClient.get<ReleaseList>('/v1/assets'),
    staleTime: 60_000,
  });
}

export function useDeviceAssets(imei: string | undefined) {
  return useQuery({
    queryKey: ['assets', 'device', imei],
    queryFn: () =>
      restClient.get<DeviceAssetsResult>(`/v1/device/${encodeURIComponent(imei ?? '')}/assets`),
    enabled: Boolean(imei),
    staleTime: 5_000,
    retry: false,
  });
}

export function useAssetAdoption() {
  return useQuery({
    queryKey: ['assets', 'adoption'],
    queryFn: () => restClient.get<AdoptionResult>('/v1/assets/adoption'),
    staleTime: 15_000,
  });
}

export interface ProgressEvent {
  at: number;
  stage: string;
  detail?: string;
}

export interface InstallProgress {
  deviceId: string;
  filename: string;
  stage?: string;
  kind?: string;
  name?: string;
  version?: string;
  detail?: string;
  bytesLoaded?: number;
  totalBytes?: number;
  percent: number;
  updatedAt: number;
  events?: ProgressEvent[];
}

export interface ActiveInstallsResult {
  installs: InstallProgress[];
}

export function useActiveInstalls(enabled = true) {
  return useQuery({
    queryKey: ['assets', 'progress'],
    queryFn: () => restClient.get<ActiveInstallsResult>('/v1/download-progress'),
    enabled,
    refetchInterval: 1500,
    staleTime: 0,
    retry: false,
  });
}

export function useInstallAsset(imei: string | undefined) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (vars: { tag: string; asset: string }) =>
      restClient.post<{ dispatchId?: string; status?: string }>(
        `/v1/device/${encodeURIComponent(imei ?? '')}/assets/install`,
        { tag: vars.tag, asset: vars.asset, verifySha: true },
      ),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['assets', 'device', imei] });
      void queryClient.invalidateQueries({ queryKey: ['assets', 'adoption'] });
    },
  });
}
