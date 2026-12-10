import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useGetDevicesImeiOverview } from '@/generated-rq/devices/device-management';

export function useDeviceOverview(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();

  return useGetDevicesImeiOverview(imei ?? '', {
    query: {
      enabled: imei !== undefined && imei !== '' && organizationId !== null,
      staleTime: 10_000,
    },
  });
}
