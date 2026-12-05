import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

import {
  useGetDeviceInbox,
} from '@/generated-rq/inbox/device-inbox';

import type { InboxStatus } from '@vyzorix/api-client';

export function useInbox(params?: { status?: InboxStatus | 'all'; page?: number; limit?: number }) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceInbox(
    { status: params?.status, page: params?.page, limit: params?.limit },
    {
      query: {
        enabled: organizationId !== null,

        queryFn: async () => {
return await import('@/generated-rq/inbox/device-inbox').then((m) =>
  m.getDeviceInbox({ status: params?.status, page: params?.page, limit: params?.limit }),
);
          
        },
      },
    },
  );
}
