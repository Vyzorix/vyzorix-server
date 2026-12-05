import { useMutation, useQueryClient } from '@tanstack/react-query';
import { normalizeWireCancelResult } from './_wire';
import {
  postUpdatesHistoryPushIdCancel,
  invalidateGetUpdatesHistory,
  invalidateGetUpdatesHistoryPushId,
} from '@/generated-rq/updates/update-management';
import type { UpdatePush } from '@vyzorix/api-client';

export function useCancelUpdate() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ pushId }: { pushId: string }): Promise<UpdatePush> => {
return normalizeWireCancelResult(await postUpdatesHistoryPushIdCancel(pushId));
      
    },
    onSuccess: (_, { pushId }) => {

      void invalidateGetUpdatesHistory(queryClient);
      void invalidateGetUpdatesHistoryPushId(queryClient, pushId);
    },
  });
}
