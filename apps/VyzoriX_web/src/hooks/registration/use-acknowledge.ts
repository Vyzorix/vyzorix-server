import { useMutation, useQueryClient } from '@tanstack/react-query';
import { normalizeAckResult } from './_wire';
import {
  postDeviceInboxImeiAck,
  invalidateGetDeviceInbox,
  invalidateGetDeviceInboxImei,
} from '@/generated-rq/inbox/device-inbox';
import type { AckResult, AcknowledgeAction } from '@vyzorix/api-client';

export interface AcknowledgeInboxVariables {
  imei: string;
  data: { action: AcknowledgeAction; notes?: string };
}

export function useAcknowledgeInbox() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ imei, data }: AcknowledgeInboxVariables): Promise<AckResult> => {
return normalizeAckResult(await postDeviceInboxImeiAck(imei, { action: data.action, notes: data.notes }));
      
    },
    onSuccess: (_, { imei }) => {

      void invalidateGetDeviceInbox(queryClient);
      void invalidateGetDeviceInboxImei(queryClient, imei);
    },
  });
}
