import { createFileRoute } from '@tanstack/react-router';
import { LoadingPlaceholder } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { ClientOnly } from '@/ui/components/shared/client-only';
import { InstanceAdminsPage } from '@/ui/pages/instance-admins/instance-admins-page';

function InstanceAdminsRoute() {
  return (
    <ClientOnly
      fallback={
        <Page title="Instance admins" subTitle="Who can administer this deployment">
          <LoadingPlaceholder text="Loading instance administrators…" />
        </Page>
      }
    >
      <InstanceAdminsPage />
    </ClientOnly>
  );
}

export const Route = createFileRoute('/app/admin/instance-admins/')({
  component: InstanceAdminsRoute,
});
