import { createFileRoute } from '@tanstack/react-router';
import { ScreensPage } from '@/ui/pages/screens/screens-page';

interface ScreensSearch {
  imei?: string;
  package?: string;
}

function ScreensRoute() {
  const search = Route.useSearch();

  return (
    <ScreensPage
      imei={search.imei && search.imei.length > 0 ? search.imei : null}
      initialPackage={search.package && search.package.length > 0 ? search.package : null}
    />
  );
}

export const Route = createFileRoute('/app/launcher/screens/')({
  validateSearch: (search: Record<string, unknown>): ScreensSearch => ({
    imei: typeof search.imei === 'string' ? search.imei : undefined,
    package: typeof search.package === 'string' ? search.package : undefined,
  }),
  component: ScreensRoute,
});
