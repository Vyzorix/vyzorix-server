import {
  useGetNotificationsProviders,
  useGetNotificationsProvidersProviderMembers,
  useGetNotificationsProvidersProviderServices,
  usePostNotificationsProvidersProvider,
  usePostNotificationsProvidersProviderService,
  useDeleteNotificationsProvidersProvider,
} from '@/generated-rq/notifications/notifications';

export function useProviderConnections() {
  return useGetNotificationsProviders({ query: { refetchInterval: 60_000 } });
}

export function useConnectProvider() {
  return usePostNotificationsProvidersProvider();
}

export function useDisconnectProvider() {
  return useDeleteNotificationsProvidersProvider();
}

export function useProviderMembers(provider?: string) {
  return useGetNotificationsProvidersProviderMembers(provider ?? '', {
    query: { enabled: Boolean(provider) },
  });
}

// usePagerDutyServices lists the services in the member's linked account. The
// query only runs once the account is linked.
export function usePagerDutyServices(enabled: boolean) {
  return useGetNotificationsProvidersProviderServices('pagerduty', {
    query: { enabled },
  });
}

export function useSelectPagerDutyService() {
  return usePostNotificationsProvidersProviderService();
}

export type {
  ProviderConnection,
  ProviderConnectionListResult,
  ProviderConnectRequest,
  ProviderMember,
  ProviderMemberListResult,
  PagerDutyService,
  PagerDutyServiceListResult,
  PagerDutyServiceSelection,
} from '@vyzorix/api-client';
