import { useNavigate } from '@tanstack/react-router';
import { InfoBox, LoadingPlaceholder } from '@vyzorix/ui';
import { useDevice } from '@/hooks/device';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { Page } from '@/ui/components/layout';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { formatDateTime } from '@/ui/pages/profile/profile-page';
import { DeviceDetailHeader } from './device-detail/device-detail-header';
import { DeviceDetailTabs, visibleDeviceTabs } from './device-detail/device-detail-tabs';
import { DeviceDetailTabContent } from './device-detail/device-detail-tab-content';
import { DEVICE_DETAIL_TABS, type DeviceDetailPageProps } from './device-detail/types';

export function DeviceDetailPage({ imei, tab, onTabChange }: DeviceDetailPageProps) {
  const navigate = useNavigate();
  const device = useDevice(imei);
  const capabilities = useCapabilities();
  const isOwner = device.data?.is_owner === true;
  const tabAllowed =
    (tab !== 'diagnostics' || isOwner) &&
    (tab === 'overview' ||
      capabilities.canSurface(tab, 'read') ||
      capabilities.canSurface(tab, 'write') ||
      capabilities.canSurface(tab, 'delete'));
  const activeTab = tabAllowed ? tab : 'overview';
  const visible = visibleDeviceTabs(capabilities, isOwner);
  const hiddenTabs = DEVICE_DETAIL_TABS.filter(
    (candidate) => !visible.some((shown) => shown.value === candidate.value),
  );
  // Wait for both the capability map and the device (ownership decides whether
  // Diagnostics is visible) before judging the tab set, so the notice does not
  // flash while the page is still loading.
  const ready = !capabilities.isLoading && !device.isLoading && device.data !== undefined;
  const name = device.data?.device_name?.trim() || imei;
  const model = [device.data?.manufacturer, device.data?.model].filter(Boolean).join(' ');
  const subTitle = [
    imei,
    model,
    device.data?.os_version ? `Android ${device.data.os_version}` : '',
    device.data?.last_seen ? `Last seen ${formatDateTime(device.data.last_seen)}` : '',
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <Page
      title={name}
      subTitle={subTitle}
      actions={<DeviceDetailHeader imei={imei} device={device.data} />}
    >
      <DeviceDetailTabs value={activeTab} onChange={onTabChange} isOwner={isOwner} />

      {ready && hiddenTabs.length > 0 ? (
        <InfoBox title="Limited view">You can only see these sections.</InfoBox>
      ) : null}

      {device.isLoading && !device.data ? (
        <LoadingPlaceholder text="Loading device…" />
      ) : device.isError ? (
        <ApiErrorSurface
          title="Could not load this device"
          error={device.error}
          onRetry={() => void device.refetch()}
        />
      ) : (
        <DeviceDetailTabContent
          imei={imei}
          tab={activeTab}
          onTabChange={onTabChange}
          onDeregistered={() => void navigate({ to: '/app/devices' })}
          online={device.data?.status === 'online'}
          isOwner={isOwner}
        />
      )}
    </Page>
  );
}
