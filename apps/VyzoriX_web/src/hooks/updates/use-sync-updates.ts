import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  postUpdatesSync,
  invalidateGetUpdatesVersions,
  invalidateGetUpdatesStatus,
  invalidateGetUpdatesChangelog,
} from '@/generated-rq/updates/update-management';

export interface SyncResult {
  status: string;
  startedAt: Date;
  versionsFound?: number;
}

export function useSyncUpdates() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (): Promise<SyncResult> => {
const result = await postUpdatesSync();
return {
  status: result.status ?? 'syncing',
  startedAt: result.startedAt ? new Date(result.startedAt) : new Date(),
  versionsFound: result.versionsFound,
};
      
    },
    onSuccess: () => {

      void invalidateGetUpdatesVersions(queryClient);
      void invalidateGetUpdatesStatus(queryClient);
      void invalidateGetUpdatesChangelog(queryClient);
    },
  });
}
