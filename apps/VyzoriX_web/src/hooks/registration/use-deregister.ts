import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  deleteDevicesImei,
  invalidateGetDevices,
  invalidateGetDevicesImei,
} from '@/generated-rq/devices/device-management';
import type { DeregisterResult } from '@vyzorix/api-client';


export interface DeregisterDeviceVariables {
  imei: string;
  hard?: boolean;
}

export function useDeregisterRegisteredDevice() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ imei }: DeregisterDeviceVariables): Promise<DeregisterResult> => {
await deleteDevicesImei(imei);
return {
  imei,
  status: 'deregistered',
  deregisteredAt: new Date(),
  retentionUntil: new Date(Date.now() + 30 * 24 * 60 * 60 * 1000),
};
      
    },
    onSuccess: (_, { imei }) => {

      void invalidateGetDevices(queryClient);
      void invalidateGetDevicesImei(queryClient, imei);
    },
  });
}

export type { DeregisterResult };
