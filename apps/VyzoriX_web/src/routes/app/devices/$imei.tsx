import { createFileRoute } from '@tanstack/react-router';
import { DeviceDetailPage } from '@/ui/pages/devices/device-detail-page';
import { isDeviceDetailTab, type DeviceDetailTab } from '@/ui/pages/devices/device-detail/types';

interface DeviceDetailSearch {
  tab?: DeviceDetailTab;
}

function DeviceDetailRoute() {
  const { imei } = Route.useParams();
  const { tab } = Route.useSearch();
  const navigate = Route.useNavigate();
  const active: DeviceDetailTab = isDeviceDetailTab(tab) ? tab : 'overview';

  return (
    <DeviceDetailPage
      imei={imei}
      tab={active}
      onTabChange={(next) => void navigate({ search: { tab: next } as never, replace: true })}
    />
  );
}

export const Route = createFileRoute('/app/devices/$imei')({
  validateSearch: (search: Record<string, unknown>): DeviceDetailSearch => ({
    tab: typeof search.tab === 'string' && isDeviceDetailTab(search.tab) ? search.tab : undefined,
  }),
  component: DeviceDetailRoute,
});
