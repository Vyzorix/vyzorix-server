import { useQueryClient } from '@tanstack/react-query';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import {
  useGetDeployImeiSecretsApp,
  usePostDeployImeiSecretsApp,
  useDeleteDeployImeiSecretsAppKey,
  invalidateGetDeployImeiSecretsApp,
  invalidateGetDeployImeiDocument,
} from '@/generated-rq/deploy/deploy';
import { deployAppSecretsFromWire, type DeployAppSecrets } from '@vyzorix/api-client';

/**
 * The approval query the deploy secret routes accept when the organisation's
 * policy requires a second administrator. Passing it here means a caller never
 * has to append `?approval=` by hand.
 */
function approvalParams(approvalId: string | null | undefined) {
  return approvalId ? { approval: approvalId } : undefined;
}

export function useDeployAppSecrets(
  imei: string | undefined,
  app: string | undefined,
  approvalId?: string | null,
  enabled = true,
) {
  const organizationId = useCurrentOrganizationId();

  return useGetDeployImeiSecretsApp<DeployAppSecrets>(
    imei ?? '',
    app ?? '',
    approvalParams(approvalId),
    {
      query: {
        enabled:
          enabled &&
          imei !== undefined &&
          imei !== '' &&
          app !== undefined &&
          app !== '' &&
          organizationId !== null,
        select: deployAppSecretsFromWire,
      },
    },
  );
}

export function useSetDeploySecret(imei: string, app: string, approvalId?: string | null) {
  const queryClient = useQueryClient();
  const mutation = usePostDeployImeiSecretsApp({
    mutation: {
      onSuccess: () => {
        void invalidateGetDeployImeiSecretsApp(queryClient, imei, app);
        void invalidateGetDeployImeiDocument(queryClient, imei);
      },
    },
  });

  return {
    ...mutation,
    setSecret: (data: { key: string; value: string }) =>
      mutation.mutateAsync({ imei, app, data, params: approvalParams(approvalId) }),
  };
}

export function useRemoveDeploySecret(imei: string, app: string, approvalId?: string | null) {
  const queryClient = useQueryClient();
  const mutation = useDeleteDeployImeiSecretsAppKey({
    mutation: {
      onSuccess: () => {
        void invalidateGetDeployImeiSecretsApp(queryClient, imei, app);
        void invalidateGetDeployImeiDocument(queryClient, imei);
      },
    },
  });

  return {
    ...mutation,
    removeSecret: (key: string) =>
      mutation.mutateAsync({ imei, app, key, params: approvalParams(approvalId) }),
  };
}
