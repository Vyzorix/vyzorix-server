import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import type { VersionListResult } from '@vyzorix/api-client';
import {
  getUpdatesVersions,
  useGetUpdatesVersions,
} from '@/generated-rq/updates/update-management';
import { normalizeWireVersionList } from './_wire';

export interface VersionParams {
  status?: string;
  page?: number;
  limit?: number;
}

export function useVersions(params?: VersionParams) {
  const organizationId = useCurrentOrganizationId();
  return useGetUpdatesVersions<VersionListResult>(
    { status: params?.status, page: params?.page, limit: params?.limit },
    {
      query: {
        enabled: organizationId !== null,
        queryFn: async () => {
return normalizeWireVersionList(
  await getUpdatesVersions({ status: params?.status, page: params?.page, limit: params?.limit }),
) as unknown as Awaited<ReturnType<typeof getUpdatesVersions>>;
          
        },
      },
    },
  );
}

export type { VersionListResult } from '@vyzorix/api-client';
