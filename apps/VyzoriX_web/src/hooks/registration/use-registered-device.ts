import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import type { RegisteredDevice } from '@vyzorix/api-client';
import { getDevicesImei, useGetDevicesImei } from '@/generated-rq/devices/device-management';
import { normalizeRegisteredDevice } from './_wire';

export function useRegisteredDevice(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();
  return useGetDevicesImei<RegisteredDevice>(
    imei ?? '',
    {
      query: {
        enabled: imei !== undefined && imei !== '' && organizationId !== null,
        queryFn: async () => {
return normalizeRegisteredDevice(await getDevicesImei(imei!)) as unknown as Awaited<ReturnType<typeof getDevicesImei>>;
          
        },
      },
    },
  );
}

export type { RegisteredDevice } from '@vyzorix/api-client';
