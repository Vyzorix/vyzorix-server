import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useGetDevicesImeiOverview } from '@/generated-rq/devices/device-management';

/**
 * One paint call for the device overview. The server omits sections the caller
 * cannot read; each tab keeps its own query for freshness.
 */
export function useDeviceOverview(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();

  return useGetDevicesImeiOverview(imei ?? '', {
    query: {
      enabled: imei !== undefined && imei !== '' && organizationId !== null,
      staleTime: 10_000,
    },
  });
}
