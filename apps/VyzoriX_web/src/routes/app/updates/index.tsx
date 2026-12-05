import { createFileRoute } from '@tanstack/react-router';
import { UpdatesPage } from '@/ui/pages/updates/updates-page';
import { isUpdatesTab, type UpdatesTab } from '@/ui/pages/updates/types';

interface UpdatesSearch {
  tab?: UpdatesTab;
  pushId?: string;
}

function UpdatesRoute() {
  const { tab, pushId } = Route.useSearch();
  const navigate = Route.useNavigate();
  const active: UpdatesTab = isUpdatesTab(tab) ? tab : 'overview';

  return (
    <UpdatesPage
      tab={active}
      pushId={pushId}
      onTabChange={(next) =>
        void navigate({ search: { tab: next } as never, replace: true })
      }
      onPushSelect={(id) =>
        void navigate({ search: { tab: 'pushes', pushId: id } as never, replace: true })
      }
      onPushBack={() =>
        void navigate({ search: { tab: 'pushes' } as never, replace: true })
      }
    />
  );
}

export const Route = createFileRoute('/app/updates/')({
  validateSearch: (search: Record<string, unknown>): UpdatesSearch => ({
    tab: typeof search.tab === 'string' && isUpdatesTab(search.tab) ? search.tab : undefined,
    pushId: typeof search.pushId === 'string' ? search.pushId : undefined,
  }),
  component: UpdatesRoute,
});
