import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';

import { useGetDeviceInboxImei, getDeviceInboxImei } from '@/generated-rq/inbox/device-inbox';

export function useInboxEntry(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceInboxImei(
    imei ?? '',
    {
      query: {
        enabled: imei !== undefined && organizationId !== null,

        queryFn: async () => {
return await getDeviceInboxImei(imei!);
          
        },
      },
    },
  );
}
