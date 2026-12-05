import { useQuery } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export interface SecurityActivityEntry {
  created_at: number;
  action: string;
  message: string;
  resource_type?: string;
  ip_address?: string;
  result: string;
}

export function useSecurityActivity(limit = 20) {
  return useQuery({
    queryKey: ['auth', 'security', 'activity', limit],
    queryFn: () =>
      customAxios<{ entries: SecurityActivityEntry[] }>({
        url: '/auth/security/activity',
        method: 'GET',
        params: { limit },
      }),
    staleTime: 30_000,
  });
}
