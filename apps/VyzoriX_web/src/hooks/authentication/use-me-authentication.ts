import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export interface MeAuthProvider {
  id: string;
  label: string;
  configured: boolean;
  connected: boolean;
}

export interface MeAuthenticationResult {
  providers: MeAuthProvider[];
  has_password: boolean;
}

const ME_AUTHENTICATION_KEY = ['auth', 'me', 'authentication'] as const;

export function useMeAuthentication() {
  return useQuery({
    queryKey: ME_AUTHENTICATION_KEY,
    queryFn: () =>
      customAxios<MeAuthenticationResult>({
        url: '/auth/me/authentication',
        method: 'GET',
      }),
    staleTime: 30_000,
  });
}

export function useDisconnectProvider() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (provider: string) =>
      customAxios<{ message: string }>({
        url: `/auth/me/authentication/${encodeURIComponent(provider)}`,
        method: 'DELETE',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ME_AUTHENTICATION_KEY }),
  });
}

export interface SetPasswordInput {
  current_password?: string;
  new_password: string;
}

export function useSetPassword() {
  return useMutation({
    mutationFn: (input: SetPasswordInput) =>
      customAxios<{ message: string }>({
        url: '/auth/me/password',
        method: 'POST',
        data: input,
      }),
  });
}

export function connectProviderUrl(provider: string): string {
  return `/v1/auth/me/authentication/${encodeURIComponent(provider)}/connect`;
}
