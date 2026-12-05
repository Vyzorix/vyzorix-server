import { useMutation, useQueryClient } from '@tanstack/react-query';
import { normalizeAckResult } from './_wire';
import {
  patchDeviceInboxImei,
  invalidateGetDeviceInbox,
  invalidateGetDeviceInboxImei,
} from '@/generated-rq/inbox/device-inbox';
import type { AckResult } from '@vyzorix/api-client';

export interface DismissInboxVariables {
  imei: string;
  data: { status: string };
}

export function useDismissInbox() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ imei, data }: DismissInboxVariables): Promise<AckResult> => {
return normalizeAckResult(await patchDeviceInboxImei(imei, data));
      
    },
    onSuccess: (_, { imei }) => {

      void invalidateGetDeviceInbox(queryClient);
      void invalidateGetDeviceInboxImei(queryClient, imei);
    },
  });
}
