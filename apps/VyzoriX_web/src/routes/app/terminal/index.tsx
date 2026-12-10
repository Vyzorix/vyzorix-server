import { createFileRoute } from '@tanstack/react-router';
import { TerminalPage } from '@/ui/pages/terminal/terminal-page';
import { isTerminalTab } from '@/ui/pages/terminal/terminal-tabs';

interface TerminalSearch {
  tab?: string;
  device?: string;
}

function TerminalRoute() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();

  const setSearch = (patch: Partial<TerminalSearch>) =>
    void navigate({ search: { ...search, ...patch } as never, replace: true });

  return (
    <TerminalPage
      tab={isTerminalTab(search.tab) ? search.tab : 'session'}
      device={search.device && search.device.length > 0 ? search.device : null}
      onTabChange={(tab) => setSearch({ tab })}
      onDeviceChange={(device) => setSearch({ device: device ?? undefined })}
    />
  );
}

export const Route = createFileRoute('/app/terminal/')({
  validateSearch: (search: Record<string, unknown>): TerminalSearch => ({
    tab: typeof search.tab === 'string' ? search.tab : undefined,

    device:
      typeof search.device === 'string'
        ? search.device
        : typeof search.imei === 'string'
          ? search.imei
          : undefined,
  }),
  component: TerminalRoute,
});
