import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import type { ChangelogEntry } from '@vyzorix/api-client';
import {
  getUpdatesChangelog,
  useGetUpdatesChangelog,
  getGetUpdatesChangelogQueryKey,
} from '@/generated-rq/updates/update-management';
import { normalizeWireChangelog } from './_wire';

export function useChangelog(version?: string) {
  const organizationId = useCurrentOrganizationId();
  const params = version ? { version } : undefined;
  return useGetUpdatesChangelog<ChangelogEntry[]>(
    params,
    {
      query: {
        queryKey: getGetUpdatesChangelogQueryKey(params),
        enabled: organizationId !== null,
        queryFn: async () => {
return normalizeWireChangelog(
  await getUpdatesChangelog(version ? { version } : undefined),
) as unknown as Awaited<ReturnType<typeof getUpdatesChangelog>>;
          
        },
      },
    },
  );
}

export type { ChangelogEntry } from '@vyzorix/api-client';
