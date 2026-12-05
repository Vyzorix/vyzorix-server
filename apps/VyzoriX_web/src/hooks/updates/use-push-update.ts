import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  postUpdatesPush,
  invalidateGetUpdatesHistory,
  invalidateGetUpdatesStatus,
  invalidateGetUpdatesVersions,
  invalidateGetUpdatesChangelog,
} from '@/generated-rq/updates/update-management';
import type { UpdatePushRequest } from '@vyzorix/api-client';
import { useUpdatesStore } from '@/stores/updates-store';
import { normalizeWirePushResult } from './_wire';

export function usePushUpdate() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (request: UpdatePushRequest) => {
return normalizeWirePushResult(await postUpdatesPush(request));
      
    },
    onSuccess: () => {

      void invalidateGetUpdatesHistory(queryClient);
      void invalidateGetUpdatesStatus(queryClient);
      void invalidateGetUpdatesVersions(queryClient);
      void invalidateGetUpdatesChangelog(queryClient);
      useUpdatesStore.getState().resetDraft();
    },
  });
}
