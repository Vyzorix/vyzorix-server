import { createFileRoute } from '@tanstack/react-router';
import { LoadingPlaceholder } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { ClientOnly } from '@/ui/components/shared/client-only';
import { SystemPage } from '@/ui/pages/admin-system/system-page';

function SystemRoute() {
  return (
    <ClientOnly
      fallback={
        <Page title="System" subTitle="What this deployment is running">
          <LoadingPlaceholder text="Loading system details…" />
        </Page>
      }
    >
      <SystemPage />
    </ClientOnly>
  );
}

export const Route = createFileRoute('/app/admin/system/')({
  component: SystemRoute,
});
