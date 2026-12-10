import { useQuery } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import type { AuthMethodsResult } from '@vyzorix/api-client/generated/schemas';

export type AuthMethods = AuthMethodsResult;

export function useAuthMethods() {
  return useQuery({
    queryKey: ['auth', 'methods'],
    queryFn: () =>
      customAxios<AuthMethodsResult>({
        url: '/auth/methods',
        method: 'GET',
      }),
    staleTime: 60_000,
  });
}
