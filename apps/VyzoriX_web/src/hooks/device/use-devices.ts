import { useCurrentOrganizationId } from "@/hooks/_shared/use-current-context";
import {
  useDeleteDevicesImei,
  useDeleteDevicesImeiTagsTag,
  useGetDeviceCount,
  useGetDeviceImeiConnectionStatus,
  useGetDevices,
  useGetDevicesImei,
  useGetDevicesImeiSettings,
  useGetDevicesImeiSettingsThresholds,
  useGetDevicesImeiStatus,
  useGetDevicesImeiTags,
  usePatchDevicesImeiSettings,
  usePatchDevicesImeiSettingsThresholds,
  usePostDeviceImeiDisconnect,
  usePostDevicesImeiTagsTag,
  usePostOrganizationsIdDevicesImeiTransfer,
  usePutDevicesImeiTags,
  useGetDeregisteredDevices,
  getGetDeregisteredDevicesQueryKey,
  usePostDeregisteredDevicesImeiRestore,
} from "@/generated-rq/devices/device-management";

export interface DeviceParams {
  page?: number;
  limit?: number;
  search?: string;
  status?: string;
  tag?: string;
  sort?: string;
  order?: string;
}

export function useDevices(params?: DeviceParams) {
  const organizationId = useCurrentOrganizationId();
  return useGetDevices(
    {
      page: params?.page,
      limit: params?.limit,
      search: params?.search,
      status: params?.status,
      tag: params?.tag,
      sort: params?.sort,
      order: params?.order,
    },
    { query: { enabled: organizationId !== null, staleTime: 15_000 } },
  );
}

export function useDevice(imei: string | undefined) {
  const organizationId = useCurrentOrganizationId();
  return useGetDevicesImei(imei ?? "", {
    query: {
      enabled: imei !== undefined && imei !== "" && organizationId !== null,
      staleTime: 10_000,
    },
  });
}

export function useDeviceCount() {
  const organizationId = useCurrentOrganizationId();
  return useGetDeviceCount({ query: { enabled: organizationId !== null } });
}

export function useDeviceStatus(imei: string | undefined, enabled = true) {
  const organizationId = useCurrentOrganizationId();
  return useGetDevicesImeiStatus(imei ?? "", {
    query: {
      enabled: enabled && imei !== undefined && imei !== "" && organizationId !== null,
      staleTime: 10_000,
    },
  });
}

export function useDeviceSettings(imei: string | undefined) {
  return useGetDevicesImeiSettings(imei ?? "", {
    query: { enabled: imei !== undefined && imei !== "" },
  });
}

export function useUpdateDeviceSettings() {
  return usePatchDevicesImeiSettings();
}

export function useDeviceThresholds(imei: string | undefined) {
  return useGetDevicesImeiSettingsThresholds(imei ?? "", {
    query: { enabled: imei !== undefined && imei !== "" },
  });
}

export function useUpdateDeviceThresholds() {
  return usePatchDevicesImeiSettingsThresholds();
}

export function useDeviceConnectionStatus(imei: string | undefined, enabled = true) {
  return useGetDeviceImeiConnectionStatus(imei ?? "", {
    query: { enabled: enabled && imei !== undefined && imei !== "" },
  });
}

export function useDisconnectDevice() {
  return usePostDeviceImeiDisconnect();
}

export function useDeviceTags(imei: string | undefined, enabled = true) {
  return useGetDevicesImeiTags(imei ?? "", {
    query: { enabled: enabled && imei !== undefined && imei !== "" },
  });
}

export function useSetDeviceTags() {
  return usePutDevicesImeiTags();
}

export function useAddDeviceTag() {
  return usePostDevicesImeiTagsTag();
}

export function useRemoveDeviceTag() {
  return useDeleteDevicesImeiTagsTag();
}

export function useDeregisterDevice() {
  return useDeleteDevicesImei();
}

export function useTransferDevice() {
  return usePostOrganizationsIdDevicesImeiTransfer();
}

export function useDeregisteredDevices() {
  return useGetDeregisteredDevices({
    query: { queryKey: getGetDeregisteredDevicesQueryKey() },
  });
}

export function useRestoreDevice() {
  return usePostDeregisteredDevicesImeiRestore();
}
