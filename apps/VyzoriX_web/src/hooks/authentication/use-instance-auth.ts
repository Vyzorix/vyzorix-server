import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

export type RegistrationMode = 'open' | 'invite_only' | 'closed';

export interface InstanceAuthSettings {
  registration_mode: RegistrationMode;
  allowed_registration_domains: string[];
  google_allowed_hd: string[];
  github_allowed_orgs: string[];
  password_sign_in: boolean;
  updated_at: number;
}

export interface AuthMethodUsage {
  id: string;
  label: string;
  accounts: number;
}

export interface AuthProviderAvailability {
  id: string;
  label: string;
  configured: boolean;
}

export interface InstanceAuthUsage {
  methods: AuthMethodUsage[];
  total_accounts: number;
  mfa_accounts: number;
  password_only_accounts: number;
  providers: AuthProviderAvailability[];
}

const SETTINGS_KEY = ['instance', 'authentication'] as const;
const USAGE_KEY = ['instance', 'authentication', 'usage'] as const;

export function useInstanceAuth() {
  return useQuery({
    queryKey: SETTINGS_KEY,
    queryFn: () =>
      customAxios<InstanceAuthSettings>({
        url: '/instance/authentication',
        method: 'GET',
      }),
    staleTime: 0,
    refetchOnMount: 'always',
    refetchOnReconnect: true,
  });
}

export function useInstanceAuthUsage() {
  return useQuery({
    queryKey: USAGE_KEY,
    queryFn: () =>
      customAxios<InstanceAuthUsage>({
        url: '/instance/authentication/usage',
        method: 'GET',
      }),
    staleTime: 0,
    refetchOnMount: 'always',
    refetchOnReconnect: true,
  });
}

export type UpdateInstanceAuthInput = Omit<InstanceAuthSettings, 'updated_at'> & {

  expected_updated_at?: number;
};

export function useUpdateInstanceAuth() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (input: UpdateInstanceAuthInput) =>
      customAxios<InstanceAuthSettings>({
        url: '/instance/authentication',
        method: 'PUT',
        data: input,
      }),
    onSuccess: (data) => {
      queryClient.setQueryData(SETTINGS_KEY, data);
      void queryClient.invalidateQueries({ queryKey: USAGE_KEY });
    },
  });
}
