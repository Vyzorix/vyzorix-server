import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import type { UpdateStatusResponse } from '@vyzorix/api-client';
import {
  getUpdatesStatus,
  useGetUpdatesStatus,
} from '@/generated-rq/updates/update-management';
import { normalizeWireUpdateStatus } from './_wire';

export function useUpdateStatus(options?: { enabled?: boolean }) {
  const organizationId = useCurrentOrganizationId();
  return useGetUpdatesStatus<UpdateStatusResponse>({
    query: {
      enabled: (options?.enabled ?? true) && organizationId !== null,
      queryFn: async () => {
return normalizeWireUpdateStatus(await getUpdatesStatus()) as unknown as Awaited<ReturnType<typeof getUpdatesStatus>>;

      },
    },
  });
}
