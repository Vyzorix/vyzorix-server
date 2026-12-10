import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';

import type {
  OIDCDiscoveryResult,
  OIDCStatus,
  OrganizationOIDCConfig,
  SetOrganizationOIDCConfigRequest,
} from '@vyzorix/api-client/generated/schemas';

export type {
  OIDCDiscoveryResult,
  OIDCStatus,
  OrganizationOIDCConfig,
  SetOrganizationOIDCConfigRequest,
};

const oidcKey = (organizationId: string) => ['organization', organizationId, 'sso'] as const;

export function useOrganizationOIDC(organizationId: string | null | undefined) {
  return useQuery({
    queryKey: oidcKey(organizationId ?? ''),
    queryFn: () =>
      customAxios<OrganizationOIDCConfig>({
        url: `/organizations/${encodeURIComponent(organizationId!)}/sso`,
        method: 'GET',
      }),
    enabled: Boolean(organizationId),
    staleTime: 0,
    refetchOnMount: 'always',
  });
}

export function useSaveOrganizationOIDC(organizationId: string) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (input: SetOrganizationOIDCConfigRequest) =>
      customAxios<OrganizationOIDCConfig>({
        url: `/organizations/${encodeURIComponent(organizationId)}/sso`,
        method: 'PUT',
        data: input,
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: oidcKey(organizationId) }),
  });
}

export function useDeleteOrganizationOIDC(organizationId: string) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () =>
      customAxios<{ message: string }>({
        url: `/organizations/${encodeURIComponent(organizationId)}/sso`,
        method: 'DELETE',
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: oidcKey(organizationId) }),
  });
}

export function useTestOrganizationOIDC(organizationId: string) {
  return useMutation({
    mutationFn: () =>
      customAxios<OIDCDiscoveryResult>({
        url: `/organizations/${encodeURIComponent(organizationId)}/sso/test`,
        method: 'POST',
      }),
  });
}

export function useOIDCStatus(organizationId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['auth', 'sso', organizationId],
    queryFn: () =>
      customAxios<OIDCStatus>({
        url: `/auth/sso/${encodeURIComponent(organizationId)}`,
        method: 'GET',
      }),
    enabled: enabled && organizationId.trim().length > 0,
    staleTime: 30_000,
  });
}
