import { useMutation, useQueryClient } from '@tanstack/react-query';
import { customAxios } from '@vyzorix/api-client/generated';
import {
  getGetDevicesImeiQueryKey,
  getGetDevicesQueryKey,
} from '@/generated-rq/devices/device-management';
import { getGetMePrivacyQueryKey } from '@/generated-rq/settings/user-settings';

export function useSetDevicePersonal(imei: string) {
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: async (personal: boolean) => {
      await customAxios({
        url: `/v1/me/privacy/devices/${encodeURIComponent(imei)}`,
        method: personal ? 'POST' : 'DELETE',
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: getGetDevicesImeiQueryKey(imei) });
      void queryClient.invalidateQueries({ queryKey: getGetDevicesQueryKey() });
      void queryClient.invalidateQueries({ queryKey: getGetMePrivacyQueryKey() });
    },
  });

  return {
    setPersonal: mutation.mutateAsync,
    isSaving: mutation.isPending,
    isError: mutation.isError,
    error: mutation.error,
  };
}
