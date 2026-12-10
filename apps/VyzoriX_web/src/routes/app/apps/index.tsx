import { createFileRoute } from '@tanstack/react-router';
import { AppsPage, isAppsTab, type AppsTab } from '@/ui/pages/apps';

interface AppsSearch {
  imei?: string;
  tab?: string;
}

function AppsRoute() {
  const { imei, tab } = Route.useSearch();
  const active: AppsTab = isAppsTab(tab) ? tab : 'deployed';
  return <AppsPage imei={imei} tab={active} />;
}

export const Route = createFileRoute('/app/apps/')({
  validateSearch: (search: Record<string, unknown>): AppsSearch => ({
    imei: typeof search.imei === 'string' ? search.imei : undefined,
    tab: typeof search.tab === 'string' ? search.tab : undefined,
  }),
  component: AppsRoute,
});
