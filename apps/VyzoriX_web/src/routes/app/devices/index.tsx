import { createFileRoute } from '@tanstack/react-router';
import { DeviceListPage, type DeviceListSearch } from '@/ui/pages/devices/device-list-page';

function DevicesRoute() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();

  return (
    <DeviceListPage
      search={search}
      onSearchChange={(next) => void navigate({ search: next as never, replace: true })}
    />
  );
}

export const Route = createFileRoute('/app/devices/')({
  validateSearch: (search: Record<string, unknown>): DeviceListSearch => ({
    q: typeof search.q === 'string' ? search.q : undefined,
    status: typeof search.status === 'string' ? search.status : undefined,
    tag: typeof search.tag === 'string' ? search.tag : undefined,
    sort: typeof search.sort === 'string' ? search.sort : undefined,
    order: typeof search.order === 'string' ? search.order : undefined,
    page: typeof search.page === 'string' ? search.page : undefined,
  }),
  component: DevicesRoute,
});
