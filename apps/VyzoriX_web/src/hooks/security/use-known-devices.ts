import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export interface KnownBrowser {
  id: string;
  label: string;
  browser: string;
  os: string;
  last_ip: string;
  first_seen_at: number;
  last_seen_at: number;
  trusted: boolean;
  blocked: boolean;
  trusted_until?: number;
  current: boolean;
}

const KNOWN_BROWSERS_KEY = ['auth', 'devices'] as const;

export function useKnownBrowsers() {
  return useQuery({
    queryKey: KNOWN_BROWSERS_KEY,
    queryFn: () =>
      customAxios<{ devices: KnownBrowser[] }>({
        url: '/auth/devices',
        method: 'GET',
      }),
    staleTime: 30_000,
  });
}

export function useForgetBrowser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) =>
      customAxios<void>({
        url: `/auth/devices/${encodeURIComponent(id)}`,
        method: 'DELETE',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KNOWN_BROWSERS_KEY }),
  });
}

export function useTrustBrowser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) =>
      customAxios<void>({
        url: `/auth/devices/${encodeURIComponent(id)}/trust`,
        method: 'POST',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KNOWN_BROWSERS_KEY }),
  });
}

export function useUntrustBrowser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) =>
      customAxios<void>({
        url: `/auth/devices/${encodeURIComponent(id)}/trust`,
        method: 'DELETE',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KNOWN_BROWSERS_KEY }),
  });
}

export function useBlockBrowser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) =>
      customAxios<void>({
        url: `/auth/devices/${encodeURIComponent(id)}/block`,
        method: 'POST',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KNOWN_BROWSERS_KEY }),
  });
}

export function useUnblockBrowser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) =>
      customAxios<void>({
        url: `/auth/devices/${encodeURIComponent(id)}/block`,
        method: 'DELETE',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KNOWN_BROWSERS_KEY }),
  });
}

export function useReportBrowser() {
  return useMutation({
    mutationFn: (id: string) =>
      customAxios<{ password_reset_required: boolean }>({
        url: `/auth/devices/${encodeURIComponent(id)}/report`,
        method: 'POST',
      }),
  });
}
