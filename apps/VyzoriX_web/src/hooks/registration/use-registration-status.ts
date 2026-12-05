import { normalizeInboxEntry } from './_wire';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { getDeviceInboxImei, useGetDeviceInboxImei } from '@/generated-rq/inbox/device-inbox';

import type { InboxStatus, InboxEntry } from '@vyzorix/api-client';

export interface RegistrationStatus {
  imei: string;
  status: InboxStatus;
  entry: InboxEntry | null;
}

export function useRegistrationStatus(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceInboxImei<RegistrationStatus | null>(
    imei ?? '',
    {
      query: {
        enabled: imei !== undefined && imei !== '' && organizationId !== null,
        queryFn: async () => {
          if (!imei) return null as unknown as Awaited<ReturnType<typeof getDeviceInboxImei>>;
          const raw = await getDeviceInboxImei(imei);
          const entry: InboxEntry | null = raw ? normalizeInboxEntry(raw) : null;
          
          if (!entry) return null as unknown as Awaited<ReturnType<typeof getDeviceInboxImei>>;
          return { imei, status: entry.status, entry } as unknown as Awaited<ReturnType<typeof getDeviceInboxImei>>;
        },
      },
    },
  );
}

export type { InboxStatus, InboxEntry } from '@vyzorix/api-client';
